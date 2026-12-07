# Prior art: LLM/agent observability platforms vs Lucius

Researched 2026-12-07. Sources were read from upstream git at these commits: langfuse `3f5a1be`, langfuse-docs `28d6932`, opik `316de6f`, lmnr `95cc998`, helicone `9254d10`, otel-collector-contrib `19422ed`, signoz-otel-collector `756319c`, clickhouse-docs `8903628`. langfuse.com and clickhouse.com returned 403, so I cite the same pages through their GitHub sources.

## TL;DR
- **Opik is the closest stack to Lucius:** MySQL 8.4, ClickHouse with ZooKeeper, Redis Streams with consumer groups, and MinIO. But it writes spans to ClickHouse straight from the API with `async_insert=1,wait_for_async_insert=1,async_insert_deduplicate=1`. It has no outbox.
- **Langfuse v3/v4** writes the raw event to S3 first and puts only a reference on a Redis/BullMQ queue. A worker then builds the row and batch-inserts it into ClickHouse. Two requirements: Redis must run with `maxmemory-policy=noeviction`, and ClickHouse must run in UTC.
- **Langfuse moved away from updates and ReplacingMergeTree reads.** v3 turned every update into a new insert on a `ReplacingMergeTree(event_ts, is_deleted)` table and removed duplicates at read time (`FINAL`, `LIMIT BY`, aggregations). They call that a "hidden tax" and in 2026 moved to one wide, mostly immutable table. Lucius's JSONL events are append-only, so make them immutable from the start.
- **Raw blob first vs Lucius's outbox:** Langfuse's S3 write and enqueue are two separate steps. It relies on deterministic object keys and the client retrying. Lucius's single MySQL transaction is stricter. Copy Langfuse's "Redis holds references, not payloads" and its replay tooling.
- **ClickHouse insert dedup only covers a finite window** (`replicated_deduplication_window` and `_seconds`). Replaying raw batches later is not protected by `insert_deduplication_token`. The row identity has to live in `ORDER BY`, and the partition key must never change for a row.
- **Large payloads:** each platform keeps big text out of the hot table. Laminar moves payloads over 100 KiB into a side table. Langfuse keeps a materialized-view table with truncated text. Helicone puts a column TTL on bodies.
- **The OTel `clickhouseexporter` and ClickStack defaults** are plain `MergeTree`, daily partitions, `ttl_only_drop_parts=1`, `Map(LowCardinality(String),String)` attributes, and bloom/text skip indexes. Those daily partitions suit high-volume logs. For a small installation, Lucius should use monthly partitions or none.
- **No platform found attributes context per request** (system prompt / tool schemas / conversation / tool output). Langfuse lists this as a limit. Langfuse has a Pi agent plugin that reports tokens with cache-read and reasoning splits plus cost. omp is a Pi fork, so that plugin could cross-check Lucius's cost numbers.

## Findings

### Langfuse
- **Why ClickHouse:** Postgres IOPS ran out and dashboards over large row-stored blobs were slow. ClickHouse is columnar, batch-insert friendly and Apache-2.0 licensed ([v3 blog](https://github.com/langfuse/langfuse-docs/blob/28d6932/content/blog/2024-12-langfuse-v3-infrastructure-evolution.mdx), [agent-scale](https://github.com/langfuse/langfuse-docs/blob/28d6932/content/resources/engineering/clickhouse-at-agent-scale.mdx)).
- **Why raw goes to S3 first:**
  - ClickHouse has no read-after-write without the "prohibitively expensive" `select_sequential_consistency`, and 90% of updates arrive within 10 s. So the worker rebuilds row state from the stored events instead of reading ClickHouse.
  - They first cached events in Redis, but hit ElastiCache network limits and Redis is ephemeral. They switched to S3 with only references in Redis. That made replay possible and cut web CPU, because serialising payloads into Redis was expensive.
  - Source: v3 blog.
- **How the write path works:**
  - `processEventBatch` uploads the events to keys like `<projectId>/<entityType>/<eventBodyId>/<eventId>.json` or `otel/<projectId>/yyyy/mm/dd/hh/mm/<id>.json`.
  - If the upload fails, the request fails ("aborting event processing").
  - Otherwise it enqueues a BullMQ job containing `fileKey`. The job is sharded by `projectId-eventBodyId` and delayed by up to 5 s so updates to the same object get batched.
  - Between 23:45 and 00:15 UTC it adds a longer delay "to avoid duplicates for out-of-order processing". The sort key contains `toDate(start_time)`, so a row that crosses midnight lands under a different key and no longer collapses as a duplicate.
  - Source: [processEventBatch.ts](https://github.com/langfuse/langfuse/blob/3f5a1be/packages/shared/src/server/ingestion/processEventBatch.ts). The same keys are parsed by the "admin replay endpoint and operator replay script" ([eventBucketPath.ts](https://github.com/langfuse/langfuse/blob/3f5a1be/packages/shared/src/server/ingestion/eventBucketPath.ts)).
- **ClickHouse writer:**
  - `ClickhouseWriter.addToQueue` pushes rows into an in-memory buffer, which flushes on a batch-size or interval trigger with retries ([index.ts](https://github.com/langfuse/langfuse/blob/3f5a1be/worker/src/services/ClickhouseWriter/index.ts)). On the server side they also use `async_inserts`.
  - [INFERENCE] The job seems to finish before the flush, so a worker crash loses buffered rows until someone replays from S3. Lucius's XACK-after-insert is stricter.
- **Schema:**
  - v3 `observations`: `ReplacingMergeTree(event_ts, is_deleted)`, `PARTITION BY toYYYYMM(start_time)`, `ORDER BY (project_id, type, toDate(start_time), id)`, bloom filters on ids ([0002](https://github.com/langfuse/langfuse/blob/3f5a1be/packages/shared/clickhouse/migrations/canonical/0002_observations.up.sql)).
  - v4 `events_full` keeps `ORDER BY (project_id, toStartOfMinute(start_time), xxHash32(trace_id), span_id, start_time)` and adds `index_granularity_bytes='64Mi'` for big rows, `Map(LowCardinality(String), Decimal(18,12))` for cost and usage details, and text indexes ([0039](https://github.com/langfuse/langfuse/blob/3f5a1be/packages/shared/clickhouse/migrations/canonical/0039_create_events_full.up.sql)).
  - An MV-fed `events_core` table holds truncated text for dashboards ([0040/0041](https://github.com/langfuse/langfuse/blob/3f5a1be/packages/shared/clickhouse/migrations/canonical/0041_create_events_core_mv.up.sql)).
- **2026 lessons** ([simplify blog](https://github.com/langfuse/langfuse-docs/blob/28d6932/content/blog/2026-03-10-simplify-langfuse-for-scale.mdx)):
  - Duplicates "within the first minutes and hours" made short-window dashboards "near unusable".
  - `FINAL` skipped their skip indexes.
  - Joins between traces and observations ran out of memory, so they denormalised into one table.
  - Lightweight updates are fine for low-volume UI edits.
  - TTL partition drops piled up dead parts in **Keeper**, which delayed part propagation to replicas by up to 25 min. They fixed it upstream.
  - A materialized view serialised inserts; `parallel_view_processing=1` fixed it.
  - `ClickHouse must run with its timezone set to UTC` ([clickhouse.mdx](https://github.com/langfuse/langfuse-docs/blob/28d6932/content/self-hosting/deployment/infrastructure/clickhouse.mdx)).
- **Redis requirements** ([cache.mdx](https://github.com/langfuse/langfuse-docs/blob/28d6932/content/self-hosting/deployment/infrastructure/cache.mdx)):
  - Redis 7+ with `maxmemory-policy=noeviction`.
  - Sizing is about 1 GB per 100k events/min.
  - Eviction, `FLUSHALL` or a failover can invalidate BullMQ job locks and leave the worker "running while it silently stops consuming". They added a `failIfQueueConsumptionStuck` health check for this.

### Other platforms
- **Opik:**
  - Compose runs `mysql:8.4.2`, Redis 7.2, ClickHouse plus `zookeeper:3.9.7`, and MinIO ([compose](https://github.com/comet-ml/opik/blob/main/deployment/docker-compose/docker-compose.yaml)).
  - Tables are `ReplacingMergeTree(last_updated_at)`, e.g. traces `ORDER BY (workspace_id, project_id, id)` ([init](https://github.com/comet-ml/opik/blob/316de6f/apps/opik-backend/src/main/resources/liquibase/db-app-analytics/migrations/000001_init_script.sql)).
  - Making the tables replicated later took a migration with `ATTACH PARTITION` ([000017](https://github.com/comet-ml/opik/blob/316de6f/apps/opik-backend/src/main/resources/liquibase/db-app-analytics/migrations/000017_change_tables_to_replicated.sql)). That supports Lucius's plan to start replicated.
  - Redis Streams with consumer groups handle background jobs, with `claimIntervalRatio` for pending-message claims and `use_skip_indexes_if_final=1,do_not_merge_across_partitions_select_final=1` ([config.yml](https://github.com/comet-ml/opik/blob/316de6f/apps/opik-backend/config.yml)).
- **Laminar:**
  - Rust app server with RabbitMQ, ClickHouse, Postgres, Valkey and Quickwit ([compose](https://github.com/lmnr-ai/lmnr/blob/95cc998/docker-compose-full.yml)).
  - Spans use plain `MergeTree ORDER BY (project_id, trace_id, start_time, span_id)` with a projection that leaves out input/output ([33](https://github.com/lmnr-ai/lmnr/blob/95cc998/frontend/lib/clickhouse/migrations/33_spans_new_order_with_projection.sql)).
  - Payloads over 100 KiB go to `spans_large_io` (`ReplacingMergeTree`, so "a retried consumer batch" collapses), because 0.3% of rows were 70% of the bytes ([88](https://github.com/lmnr-ai/lmnr/blob/95cc998/frontend/lib/clickhouse/migrations/88_spans_large_io.sql)).
- **Helicone:**
  - The proxy sends logs to Kafka after it has returned the response ([availability.mdx](https://github.com/Helicone/helicone/blob/9254d10/docs/references/availability.mdx)). Bodies go to MinIO/S3.
  - `request_response_rmt` is `ReplacingMergeTree(updated_at)`, `PARTITION BY toYYYYMM`, with column-level `TTL ... + toIntervalMonth(3)` on request/response bodies and bloom filters on `mapKeys`/`mapValues` ([schema_41](https://github.com/Helicone/helicone/blob/9254d10/clickhouse/migrations/schema_41_request_response_replacing_merge_tree.sql)).
- **OpenLIT:** ClickHouse plus NATS with JetStream, and the app exposes OTLP on 4317/4318 ([compose](https://github.com/openlit/openlit/blob/main/docker-compose.yml)). [INFERENCE] The flow is OTLP receiver, then NATS, then a ClickHouse writer.
- **Phoenix:** no ClickHouse. It runs on SQLite by default or Postgres (`PHOENIX_SQL_DATABASE_URL`, [config.py](https://github.com/Arize-ai/phoenix/blob/main/src/phoenix/config.py)) with an in-process asyncio `BulkInserter`. It updates model prices automatically ([config docs](https://arize.com/docs/phoenix/self-hosting/configuration), seen in a search snippet only).

### OTel-to-ClickHouse reference schemas
- **`clickhouseexporter` `otel_logs`** ([logs_table.sql](https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/19422ed/exporter/clickhouseexporter/internal/sqltemplates/logs_table.sql)):
  - Engine is `MergeTree` by default (configurable via `table_engine`).
  - `PARTITION BY toDate(Timestamp)`, `ORDER BY (toStartOfFiveMinutes(Timestamp), ServiceName, Timestamp)`.
  - `SETTINGS ttl_only_drop_parts=1`.
  - Resource, scope and log attributes are `Map(LowCardinality(String), String) CODEC(ZSTD(3))`, with `bloom_filter(0.01)` on map keys and values, or `text` indexes when full-text search is enabled. `Timestamp` uses `Delta(8)+ZSTD`.
  - Frequently used resource keys are `MATERIALIZED` into their own columns.
- **`otel_traces`:** `PRIMARY KEY (ServiceName, SpanName, toDateTime(Timestamp))`. The README says production should use `create_schema: false` and own the DDL ([README](https://github.com/open-telemetry/opentelemetry-collector-contrib/blob/19422ed/exporter/clickhouseexporter/README.md)).
- **ClickStack** uses the same exporter tables ([schemas.md](https://github.com/ClickHouse/clickhouse-docs/blob/8903628/docs/use-cases/observability/clickstack/ingesting-data/schemas.md)). Its guidance:
  - Keep `Map`, not `JSON`, unless the key set is small and stable ([map-vs-json](https://github.com/ClickHouse/clickhouse-docs/blob/8903628/docs/use-cases/observability/clickstack/ingesting-data/schema/map-vs-json.md)).
  - Materialize the attributes you query often.
  - Lead the primary key with your dominant filter ([tuning](https://github.com/ClickHouse/clickhouse-docs/blob/8903628/docs/use-cases/observability/clickstack/managed-onboarding/tuning-clickstack-schema.md)).
- **SigNoz:**
  - `signoz_index_v3`: `MergeTree`, `PARTITION BY toDate(timestamp)`, `ORDER BY (ts_bucket_start, resource_fingerprint, has_error, name, timestamp)`.
  - `logs_v2` partitions by `(toDate, _retention_days, ...)`, which gives per-row retention.
  - Resources live in a separate fingerprint table ([traces_migrations.go](https://github.com/SigNoz/signoz-otel-collector/blob/756319c/cmd/signozschemamigrator/schema_migrator/traces_migrations.go), [v2_squashed_logs](https://github.com/SigNoz/signoz-otel-collector/blob/756319c/cmd/signozschemamigrator/schema_migrator/v2_squashed_logs_migration.go)).
- **ClickHouse dedup rules:**
  - Replicated tables deduplicate inserts by `block_id` or `insert_deduplication_token`, but only within `replicated_deduplication_window`/`_seconds`.
  - Materialized-view targets also need `deduplicate_blocks_in_dependent_materialized_views=1`.
  - Retries must use the same settings and block split ([dedup guide](https://github.com/ClickHouse/clickhouse-docs/blob/8903628/docs/guides/developer/deduplicating-inserts-on-retries.md)).
  - ReplacingMergeTree treats rows with the same `ORDER BY` as duplicates, merges only within a partition, and gives eventual results; `FINAL` is required for exact reads ([RMT guide](https://github.com/ClickHouse/clickhouse-docs/blob/8903628/docs/guides/developer/replacing-merge-tree.md)).

### Existing coverage of omp, Claude Code and Codex
- **Langfuse** traces Claude Code and Codex through Stop hooks and Pi through `@langfuse/pi-observability-plugin`.
  - The Pi plugin reports turns, generations, tokens "including cache-read and reasoning splits", cost, TTFT and subagents ([pi-agent.mdx](https://github.com/langfuse/langfuse-docs/blob/28d6932/content/integrations/developer-tools/pi-agent.mdx)).
  - Stated limit: "Session context files are not captured … you see the conversation and tool calls, not the assembled context" ([coding-agent-tracing](https://github.com/langfuse/langfuse-docs/blob/28d6932/content/resources/engineering/coding-agent-tracing.mdx)).
  - [UNVERIFIED] Whether omp keeps Pi's extension API, which the plugin needs.
- **Claude Code** emits the `claude_code.api_request` OTel event with `cost_usd`, token counts, `query_source` and `effort` ([docs](https://code.claude.com/docs/en/monitoring-usage); attributes taken from a search snippet because the page returned 403).
- **Codex** emits `codex.api_request`, `codex.sse_event` and `codex.tool_result` log events ([openai/codex#2103](https://github.com/openai/codex/pull/2103); event list from secondary sources, unverified).
- None of these attribute context by category.

## Implications for Lucius

**Keep**
- **The MySQL outbox for raw batches.** It is atomic, where Langfuse's S3 write plus enqueue is two steps, and it is the replay source. A single-user deployment can start with MySQL alone. Store each batch zstd-compressed in a `LONGBLOB` with a content hash, and keep it under `max_allowed_packet`.
- **XACK only after the ClickHouse insert succeeds.** Langfuse's in-memory buffer is weaker.
- **Replicated tables from day one.** Opik had to migrate to them later.

**Change**
- **Use an immutable event model.** One canonical row per harness event or request, keyed by `(source_id, file_id, byte_offset)` or a hash. No update-by-insert.
  - Use `ReplicatedReplacingMergeTree(ingested_at)` only as a replay safety net.
  - Partition by `toYYYYMM(event_time)`, where the time comes from the JSONL event and never changes.
  - `ORDER BY (harness, toDate(event_time), session_id, event_key)`. Every identity column must be in the key.
  - Read with `FINAL` plus `do_not_merge_across_partitions_select_final=1`. At this volume it costs almost nothing.
- **Plan replays around the dedup window.** A replay older than `replicated_deduplication_window_seconds` will insert duplicates. Either rely on the ReplacingMergeTree key together with `FINAL`, or replay with `ALTER TABLE … DROP PARTITION` followed by re-insert.
- **Don't copy the exporter's daily partitions.** Use monthly partitions, and use TTL only if you need it.
- **Keep large tool outputs out of the hot table.** Store token counts and byte sizes in columns. Put full text in a side table (Laminar pattern) or leave it only in the MySQL raw payload.
- **Compute cost at query time** from a versioned price table (a ClickHouse dictionary). Don't store cost at ingest the way Langfuse does, so price corrections need no reprocessing.
- **Use `DateTime64(3,'UTC')` everywhere and run ClickHouse in UTC.**

**Add**
- **Redis config:** `maxmemory-policy noeviction`, AOF `appendfsync everysec`, stream entries that carry only `batch_id` (Langfuse's reference-only pattern), and `XADD MAXLEN ~` trimming that is safe only for acked entries.
- **Recover from Redis loss.** On a `NOGROUP` error, recreate the group with `XGROUP CREATE … MKSTREAM`.
  - The outbox has to track "processed" separately from "published", so the relay can re-publish anything not yet confirmed in ClickHouse.
  - Add a liveness check: backlog greater than 0 with no acks for N minutes. This is Langfuse's stalled-worker lesson.
- **Raw OTLP staging table for Claude Code and Codex.** Copy the `otel_logs` DDL (Map attributes, bloom filters on map keys and values, `ttl_only_drop_parts`), and materialize the keys you need, such as `cost_usd` and token counts.
- **Oracle check.** Run Langfuse's Pi plugin, or Claude Code's own `cost_usd`, beside Lucius and compare tokens and cost in a test.

**Ignore at this scale**
- S3/MinIO, Redis Cluster/Sentinel, queue sharding, async inserts, read-only compute groups, `index_granularity_bytes` tuning, projections, text indexes, staging tables and propagation jobs.
- Keep the failure-drill cluster, but expect the Keeper dead-parts pitfall if you use frequent TTL partition drops.

## Open questions
- What is the real size of one omp request's JSONL? That decides whether raw payloads in MySQL stay comfortable.
- Does the omp extension API stay compatible with Pi, so the Langfuse Pi plugin could be the oracle?
- What are the current server defaults for `replicated_deduplication_window`/`_seconds` on the chosen ClickHouse version? Check `system.merge_tree_settings`.
- Should normalisation be repeatable, so that re-deriving canonical events after a parser fix becomes a planned replay?
