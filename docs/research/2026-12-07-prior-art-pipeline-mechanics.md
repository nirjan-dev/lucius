# Lucius pipeline mechanics: prior art and risks

Sources were checked on 2026-12-07. ClickHouse docs come from `ClickHouse/ClickHouse@master/docs` (commit ebdcfd7). The current LTS is **26.8** (released 2026-08-27). Redis docs come from `redis/docs@main`. MySQL defaults come from the `mysql-server@mysql-8.4.0` source. dev.mysql.com, redis.io and microservices.io returned HTTP 403 to the fetcher, so claims about those pages rest on search snippets and are marked. Abbreviations: CH = `https://github.com/ClickHouse/ClickHouse/blob/master/docs/`, RD = `https://github.com/redis/docs/blob/main/content/`.

## 1. TL;DR
- **ClickHouse 26.2 changed the defaults.** Both `async_insert=1` and `deduplicate_insert=enable` are now on by default, including for async inserts and MVs. Pin 26.8 LTS and write these settings explicitly.
- **The dedup window is 1 hour.** `replicated_deduplication_window` is 10000 blocks, but `replicated_deduplication_window_seconds` has defaulted to **3600** since 25.10. Any redelivery or replay more than 1 h after the first insert will NOT dedup. You still need ReplacingMergeTree with a deterministic event key, or a larger window.
- **`insert_deduplication_token` must map 1:1 to an exact row set.** If a redelivered batch is regrouped differently and reuses the same token, rows are silently dropped. The rule is one CH insert per source batch, with token = batch id.
- **ReplacingMergeTree only collapses duplicates inside one partition.** The partition key must come from immutable event fields (event time), never from ingest time.
- **Acked does not mean durable, on two hops.** Redis `appendfsync everysec` can lose about 1 s of acked XADDs. ClickHouse `fsync_after_insert=0` (the default) means an acked insert can vanish on power loss. Both share one host. You need a **reconciler** (MySQL receipts vs CH batch ids) or stricter fsync settings.
- **Redis 8.6 added `XADD ... IDMP pid iid`.** This is producer-side idempotency, so the relay can retry XADD safely. Redis 8.4 added `XREADGROUP ... CLAIM min-idle`, and 8.8 added `XNACK`. Pin Redis ≥ 8.6.
- **Keep the default `maxmemory-policy noeviction`.** Set an explicit `maxmemory` too. Trim streams with the `ACKED` option (Redis 8.2+), never with a plain `MAXLEN` while entries are still pending.
- **Embedded single-node Keeper is supported**, though the docs recommend dedicated Keeper hosts for production. Growing it later means `enable_reconfiguration` plus a one-node-at-a-time `reconfig add`. Adding a replica never requires recreating tables.
- **ClickHouse cannot consume Redis Streams natively.** The CH `Redis` engine is key/value only. The NATS JetStream, RabbitMQ and Kafka engines exist with at-least-once delivery. `MaterializedMySQL` was **removed in 25.1**.
- **Verdict:** outbox + Redis + worker is defensible as a learning rig but redundant for a single-user deployment. Simplest path: **Phase 1** uses MySQL as both the inbox and the queue (lease plus `SKIP LOCKED`), with one Go worker and an idempotent CH insert. **Phase 2** swaps the queue port to Redis Streams with an outbox relay.

## 2. Findings

### MySQL outbox
- **Polling with `SKIP LOCKED`.** `SELECT … FOR UPDATE SKIP LOCKED` is meant for "queue-like tables" and returns an intentionally inconsistent view ([8.4 locking reads](https://dev.mysql.com/doc/refman/8.4/en/innodb-locking-reads.html), [8.4 SELECT](https://dev.mysql.com/doc/refman/8.4/en/select.html); snippet-verified).
- **Polling publisher vs log tailing.** The polling publisher works on any SQL database, but publishing in order is tricky. Transaction-log tailing is the DB-specific alternative ([polling publisher](https://microservices.io/patterns/data/polling-publisher.html), [log tailing](https://microservices.io/patterns/data/transaction-log-tailing.html); snippet-verified).
- **Auto-increment IDs are not commit order.** The default `innodb_autoinc_lock_mode` is `AUTOINC_NO_LOCKING`, which is mode 2, interleaved ([source](https://github.com/mysql/mysql-server/blob/mysql-8.4.0/storage/innobase/handler/ha_innodb.cc)). IDs are therefore allocated before commit and can commit out of order. A relay that uses a high-water mark (`id > last_seen`) will skip late-committing lower IDs. This is a well-known pitfall ([example writeup](https://www.flowverify.co/blog/postgres-outbox-poller-skips-events-commit-order); Postgres, but the same mechanism). The fix is a `published_at IS NULL` predicate, not a cursor.
- **Size limits.** `max_allowed_packet` defaults to 64 MiB and maxes at 1 GiB ([sys_vars.cc](https://github.com/mysql/mysql-server/blob/mysql-8.4.0/sql/sys_vars.cc)). `innodb_redo_log_capacity` defaults to 100 MiB (ha_innodb.cc). [unverified for 8.4] An older doc rule says a large BLOB write must stay under about 10% of the redo log. Small zstd payloads avoid both limits.
- **CDC alternatives.** Debezium (JVM, Kafka Connect) and `go-mysql` canal both need `binlog_format=ROW` ([canal.go](https://github.com/go-mysql-org/go-mysql/blob/master/canal/canal.go), [Debezium MySQL](https://debezium.io/documentation/reference/stable/connectors/mysql)). Polling is fine at less than 1 batch/s. CDC adds binlog retention and GTID position management.

### Redis Streams
- **AOF fsync.** `appendfsync always` fsyncs once per event-loop batch. `everysec` is the default and "may lose 1 second". The doc recommends using RDB+AOF together for PostgreSQL-like safety. Defaults in `redis.conf` are `appendonly no` and `aof-use-rdb-preamble yes` ([persistence](https://github.com/redis/docs/blob/main/content/operate/oss_and_stack/management/persistence.md), [redis.conf](https://github.com/redis/redis/blob/unstable/redis.conf)).
- **Consumer state survives restart, if fsync is strong.** Consumer groups and the PEL are persisted to AOF/RDB and restored on restart. The streams doc says "AOF must be used with a strong fsync policy if persistence of messages is important" (RD`develop/data-types/streams/_index.md`).
- **Eviction.** The default policy is `noeviction`, under which writes error once `maxmemory` is reached (RD`develop/reference/eviction/index.md`). Any `allkeys-*` policy could evict the stream key.
- **Claiming and delivery counts.** `XAUTOCLAIM` increments the delivery count unless `JUSTID` is set. Entries that were trimmed or deleted are silently removed from the PEL (7.0+). `count` defaults to 100 (RD`commands/xautoclaim.md`). Redis 8.4 `XREADGROUP … CLAIM <min-idle>` returns new and idle-pending entries in one call (RD`commands/xreadgroup.md`). Redis 8.8 `XNACK SILENT|FAIL|FATAL` releases entries immediately; `FATAL` marks an entry for the DLQ. For poison messages, the doc's pattern is: once the delivery count exceeds N, XADD the entry to another stream and XACK it.
- **Trimming.** `MAXLEN ~` trimming is approximate. Since 8.2, `XADD`/`XTRIM` accept `KEEPREF|DELREF|ACKED`, and `XACKDEL` acks and deletes atomically.
- **Lag.** `XINFO GROUPS` reports `lag`, which becomes NULL after `XDEL`/trim or `SETID` (RD`commands/xinfo-groups.md`).
- **Producer idempotency (8.6).** `XADD key IDMP <pid> <iid> * …` dedups per producer. `XCFGSET IDMP-DURATION` defaults to 100 s (max 86400). `IDMP-MAXSIZE` defaults to 100 (max 10000). Both persist in AOF/RDB (RD`develop/data-types/streams/idempotency.md`).

### ClickHouse idempotency
- **Where dedup applies.** Insert dedup needs both a table-level log and a query-level switch. `Replicated*MergeTree` has the log on by default. Plain `MergeTree` has `non_replicated_deduplication_window=0`, so it never dedups. `deduplicate_insert=enable` has been the default since 26.2. The legacy `insert_deduplicate=0` no longer disables dedup. The `block_id` is a hash of the block. When `insert_deduplication_token` is set, it replaces the hash and is tracked **per partition**. Retries must use the same settings so the block split stays identical (CH`concepts/features/operations/insert/deduplicating-inserts-on-retries.mdx`).
- **Async inserts.** Async inserts dedup per query, not per flushed batch. Sync and async inserts share one log. Under async inserts an MV writes "one block in, one block out". `deduplicate_blocks_in_dependent_materialized_views=1` has been the default since 26.2.
- **Window sizes.** `replicated_deduplication_window` = 10000 (since 25.9). `replicated_deduplication_window_seconds` = 3600 (since 25.10), measured relative to the newest record (CH`reference/settings/merge-tree-settings/replicated-deduplication-window.mdx`). The `insert_deduplication_token` page still says "100": that is a stale doc.
- **Async insert defaults.** The async flush happens at 10 MiB, 200 ms (adaptive), or 450 queries. `wait_for_async_insert=1` is the default and is strongly recommended. A parse error rejects the whole query (CH`concepts/best-practices/selecting-an-insert-strategy.mdx`).
- **Batch size.** The guidance is at least 1,000 rows per insert, ideally 10k–100k, and about 1 insert/s (`snippets/_bulk_inserts.mdx`). Parts limits: `parts_to_delay_insert` 1000 and `parts_to_throw_insert` 3000 per partition, `max_parts_in_total` 100000, `max_partitions_per_insert_block` 100.
- **Replication cost.** Each replicated insert block writes about 10 Keeper entries (CH`…/mergetree-family/replication.mdx`).
- **ReplacingMergeTree semantics.** Rows dedup on the `ORDER BY` key, never on `PRIMARY KEY`, and only at merge time. With a `ver` column, the max version wins; `is_deleted` requires `ver`. Delete rows stay until `OPTIMIZE … FINAL CLEANUP`, which is still experimental (CH`…/replacingmergetree.mdx`). Merges happen per partition. With `do_not_merge_across_partitions_select_final`, or automatically since 23.12 when the partition key is a prefix of the sort key, `FINAL` runs per partition (CH`concepts/features/operations/update/replacing-merge-tree.mdx`).
- **Durability.** `fsync_after_insert=0` and `fsync_part_directory=0` are the defaults (CH`reference/settings/merge-tree-settings/fsync.mdx`). The Kafka, NATS and RabbitMQ engine docs each warn that this setup loses acked rows on page-cache loss.

### Keeper and replication
- **Embedded vs dedicated Keeper.** Keeper is bundled in the server; adding `<keeper_server>` is enough. The docs say "strongly recommend dedicated hosts" in production (`snippets/_dedicated_keeper_servers.mdx`). `force_sync=true` is the default.
- **Growing from one Keeper to three.** Converting a single-node Keeper into a cluster requires `enable_reconfiguration` on the existing node. Add nodes one at a time with `reconfig`, then update the `<zookeeper>` config. Use hostnames, never IPs, and never reuse a `server_id` (CH`guides/oss/deployment-and-scaling/keeper/index.mdx`).
- **Keeper outage.** If Keeper is unavailable, replicated tables go **read-only** at startup and INSERTs throw.
- **Replica paths and naming.** Defaults are `default_replica_path=/clickhouse/tables/{uuid}/{shard}` and `default_replica_name={replica}`. The `Replicated` database engine replicates DDL, so new replicas auto-create their tables (CH`reference/engines/database-engines/replicated.mdx`).
- **Converting existing tables.** `ATTACH TABLE t AS REPLICATED` followed by `SYSTEM RESTORE REPLICA t` converts a table, or create an empty `convert_to_replicated` flag file in its data directory (CH`reference/statements/attach.mdx`).
- **Reference topology.** There is a ready-made compose example with 3 Keepers and 2 replicas (`guides/oss/deployment-and-scaling/examples/1-shard-2-replicas.mdx`).

### Integration engines
- **Redis.** The CH `Redis` engine is a key/value store for point lookups and has no Streams support.
- **NATS.** JetStream tables give at-least-once delivery: the ack is sent after the MV insert. The JetStream stream also has its own `Duplicate Window` (2m in the doc example).
- **Kafka.** The Kafka engine with `kafka_keeper_path` (Kafka2) is experimental.
- **Error handling.** All of these engines support `*_handle_error_mode=stream|dead_letter_queue`.
- **MaterializedMySQL.** It was removed in 25.1 ([changelog 2025](https://github.com/ClickHouse/ClickHouse/blob/master/docs/resources/changelogs/oss/2025.mdx)).
- **MySQL dictionary source.** It supports `LIFETIME` plus `invalidate_query`. The MySQL table engine can do live joins.

## 3. Implications for Lucius

**Keep**
- The collector's SQLite spool, delete-after-2xx, and the Idempotency-Key. This is the real end-to-end at-least-once guarantee.
- The raw batch archive in MySQL. It is the replay source and the safety net for every acked-but-lost failure above.
- ReplicatedReplacingMergeTree with an embedded Keeper. It is cheap and covers the learning goal.

**Change**
- **Separate the raw archive from the outbox.** Store payloads in `raw_batch(id, source_id, idem_key UNIQUE, received_at, encoding, body MEDIUMBLOB zstd)`. The outbox keeps only `(id, batch_id, published_at NULL, attempts)` with an index on `(published_at, id)`. Redis messages carry only `batch_id` (claim-check pattern), so a Redis loss is recoverable from MySQL.
- **Relay loop.**
  1. `BEGIN; SELECT … WHERE published_at IS NULL ORDER BY id LIMIT 100 FOR UPDATE SKIP LOCKED`
  2. For each row: `XADD lucius:batches IDMP relay-<host> <batch_id> * batch_id <id>`
  3. `UPDATE published_at`, then `COMMIT`.

  Never use an `id >` cursor. Global order is not needed: events carry their own timestamps.
- **Worker.** Do one CH insert per source batch with `insert_deduplication_token=<batch_id>`, then XACK. Set these explicitly: `deduplicate_insert='enable'`, `async_insert=1`, `wait_for_async_insert=1`. Never regroup several stream messages under one token.
- **Tables.** Use `SETTINGS replicated_deduplication_window_seconds=604800` (cheap at this insert rate). Use `ORDER BY (…, event_id)` where `event_id` is a deterministic hash of the source file, offset and session. Use `ReplacingMergeTree(ingest_version)`, `PARTITION BY toYYYYMM(event_time)` (or none), and query with `FINAL`, which is trivial at this data size.
- **Redis config.** Set `appendonly yes`, `appendfsync always` (the throughput is negligible), `maxmemory 512mb`, `maxmemory-policy noeviction`. Run `XCFGSET lucius:batches IDMP-DURATION 86400`. Trim with `XADD … ACKED MAXLEN ~ 100000` or use `XACKDEL`.
- **Worker loop.** Read with `XREADGROUP GROUP g <stable-hostname> CLAIM 60000 … >`. When the delivery count is 5 or more, `XADD lucius:dlq` and then `XACK`. Use `XNACK SILENT` on shutdown.

**Add**
- **Reconciler job.** Find `raw_batch` ids missing from `SELECT DISTINCT batch_id FROM events` and re-enqueue them. This is the anti-entropy layer that turns the lossy acks above into eventual completeness, and it is the most valuable distributed-systems lesson in the design.
- **ClickHouse fsync.** Either `fsync_after_insert=1, fsync_part_directory=1` on the target tables, or rely on the reconciler and document that choice.
- **Database engine.** `CREATE DATABASE lucius ENGINE=Replicated('/clickhouse/databases/lucius','{shard}','{replica}')` from day one, plus `<keeper_server><enable_reconfiguration>true`, plus hostname-based Keeper config. Then the later 3-Keeper/2-replica drill needs no DDL changes.
- **Model prices.** Use a ClickHouse dictionary with a MySQL source (`LIFETIME(MIN 300 MAX 600)`) instead of Go sync code.

**Verdict on outbox + Redis + worker.** Over-built for the data volume, but not wrong.
- The outbox's real benefit is availability decoupling: ingest needs only MySQL. It matters most for native OTLP senders (Claude Code, Codex), which have no durable spool.
- Redis then duplicates a queue MySQL already has. Each hop also adds an ack-before-durable window.
- **Simplest design that still exercises queue, at-least-once and idempotency:** ingest → `raw_batch` + `work(lease_until, attempts)` in one transaction → the Go worker claims via `FOR UPDATE SKIP LOCKED` with a lease → idempotent CH insert → mark done, or DLQ once attempts exceed N → reconciler.
- This exercises leases (visibility timeout), redelivery, the poison-message DLQ, both dedup layers and anti-entropy with one fewer stateful service.
- Put the queue behind a port, and add the Redis Streams adapter plus the outbox relay in Phase 2 as a contract-tested swap.
- Dropping the outbox in favour of Redis alone is the worst option: it gives the weakest fsync, and replay data would not live in a transactional store.

**Alternatives that remove the Go worker:** CH NATS/RabbitMQ/Kafka engine plus an MV. These would replace normalisation with SQL over OTLP protobuf and give up the Go consumer, idempotency and DLQ learning. They are useful only as a reference for how CH acks after the MV insert.

## 4. Open questions
- Does the worker ever need cross-batch state, for example request/response pairing across files? If so, one-insert-per-batch needs a second derive step: an MV, or a refreshable MV over FINAL.
- What retry and queue behaviour do the native Claude Code/Codex OTLP exporters have? The answer decides whether ingest must accept while Redis is down.
- How should `event_id` be defined so it is stable across collector re-reads after log rotation or truncation (inode change)?
- Is `appendfsync always` plus `fsync_after_insert=1` acceptable on the host's disk (SSD vs HDD)? Measure before choosing.
