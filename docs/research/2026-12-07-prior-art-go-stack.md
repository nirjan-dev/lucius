# Lucius: Go libraries and test tooling check (2026-12-07)

Versions come from `proxy.golang.org/<module>/@latest`, checked today. Code claims come from module source downloaded into the Go module cache. Where I ran something myself, I say "observed".

## 1. TL;DR
- Every library on the list is maintained and fits the design. None needs replacing. Pin versions; most of them need **Go ≥ 1.26** (from their `go.mod`).
- **ClickHouse ≥ 26.2 has `async_insert=1` on by default** ([Settings.cpp](https://raw.githubusercontent.com/ClickHouse/ClickHouse/master/src/Core/Settings.cpp), history entry `{"26.2", false, true}`). The worker should set `async_insert=0` explicitly, together with `insert_deduplication_token`, on the **context given to `PrepareBatch`**.
- **ReplicatedMergeTree dedup only covers 1 hour** (`replicated_deduplication_window_seconds = 3600`, window 10000 blocks). Replaying raw batches from MySQL later than that will *not* be deduplicated. Correctness has to come from ReplacingMergeTree version columns plus `FINAL`/argMax reads.
- **go-redis gotcha (observed):** a zero-valued `XReadGroupArgs.Block` sends `BLOCK 0`, which waits forever. With the default `ContextTimeoutEnabled=false`, a 2 s context deadline did **not** unblock it: it hung for more than 4 min. Set `ContextTimeoutEnabled: true` and an explicit `Block` (e.g. 5s).
- **Redis 8.6 `XADD IDMP producer-id idempotent-id`** is supported by go-redis (`XAddArgs.ProducerID/IdempotentID`). Observed: two XADDs with the same id returned the same entry, `XLEN=1`. The relay gets idempotent publishing for free. Redis 8.4 also added `XREADGROUP … CLAIM` (`XReadGroupArgs.Claim`), which merges XAUTOCLAIM into the read loop.
- **OTLP/HTTP spec says success MUST be `HTTP 200`** with an `ExportLogsServiceResponse` body. The design's planned `202` breaks this for native Claude Code/Codex exporters. Retryable codes are only 408/429/502/503/504; every other 4xx/5xx MUST NOT be retried.
- For decoding OTLP, use **`go.opentelemetry.io/proto/slim/otlp`**. Measured on a hello-world: 31 non-std deps and 5.5 MB, against 141 deps / 16.6 MB for `proto/otlp` and 143 / 17.6 MB for `collector/pdata`. Use `pdata` only if OTLP/**JSON** has to be accepted.
- goose's ClickHouse dialect has no `ON CLUSTER` support and keeps its version table in a plain `MergeTree`. That is fine for a single node, but needs a custom store or a `Replicated` database once the cluster phase starts.
- testcontainers-go v0.45: the ClickHouse module has only a `WithZookeeper(host,port)` helper. Embedded Keeper has to be mounted via `WithConfigFile`. Modules' deprecated `RunContainer` default to old images (CH 23.3, MySQL 8.0.36, redis:7), so always call `Run(ctx, "<pinned image>")`.
- From Learn Go with Tests: write one **specification** per behaviour, with **drivers** per entry point (in-process, HTTP, CLI). Write one **contract** per port, run against both the in-memory fake and the real adapter. Separate slow tests with `testing.Short()`, and use go-approval-tests for golden output.

## 2. Library table

| Library | Latest (date) | Verdict | Gotcha for Lucius |
|---|---|---|---|
| `ClickHouse/clickhouse-go/v2` | v2.52.0 (2026-12-01) | Keep; use **native** `clickhouse.Open` (README: "When in doubt, use the native interface") | Pass settings via `clickhouse.Context(ctx, clickhouse.WithSettings(...))`. A later `WithSettings` **replaces** the map. "A batch uses only the context that you give to PrepareBatch" ([context.go](https://github.com/ClickHouse/clickhouse-go/blob/main/context.go)). `WithAsync`/`WithStdAsync` are deprecated in v2.52. Since v2.52, a context deadline no longer sets `max_execution_time` (#2101), so set that explicitly. Default `ReadTimeout` is 300 s and `DialTimeout` 30 s. Do not call `Batch.Flush()` mid-batch: it ships extra blocks and makes the block split non-deterministic across retries. |
| `ClickHouse/ch-go` | v0.76.0 (2026-11-17) | Reference only | Low-level layer under clickhouse-go. Not needed for a single user. |
| `go-sql-driver/mysql` | v1.11.0 (2026-11-27) | Keep | Needs Go 1.25+ and MySQL 8.0+ ([CHANGELOG](https://github.com/go-sql-driver/mysql/blob/master/CHANGELOG.md)). `parseTime=true` is needed to scan `DATETIME` into `time.Time`; `loc` defaults to UTC and does not change server `time_zone`. `interpolateParams=true` saves a prepare round trip, but the README warns its parser is "not fully" the server's. Keep it off, since volume is tiny. Call `SetConnMaxLifetime` (< 5 min) and set `MaxIdle = MaxOpen`. Build the DSN with `mysql.Config{…}.FormatDSN()`, not by string-gluing ([README](https://github.com/go-sql-driver/mysql#dsn-data-source-name)). |
| `redis/go-redis/v9` | v9.24.1 (2026-11-27) | Keep | Covered in the TL;DR: `Block` zero value and `ContextTimeoutEnabled`. Blocking reads get `Block + 10s` as their socket timeout (`cmdTimeout` in redis.go). There are three variants: `XAutoClaim`, `XAutoClaimWithDeleted` (returns ids trimmed from the stream, i.e. lost messages) and `XAutoClaimJustID`. `XAckDel` (Redis 8.2) acks and deletes in one call. |
| `go.opentelemetry.io/proto/slim/otlp` | v1.11.1 | **Use** | Has no gRPC/gateway code. Its descriptors live in the `opentelemetry.proto.slim` namespace, so it can coexist with the canonical module; wire format is identical ([README](https://github.com/open-telemetry/opentelemetry-proto-go#slim-otlp)). `protojson` will **not** follow OTLP/JSON rules (hex trace ids, integer enums), so use it for protobuf only. |
| `go.opentelemetry.io/proto/otlp` | v1.11.1 (2026-09-30) | Avoid | Pulls grpc and grpc-gateway. |
| `go.opentelemetry.io/collector/pdata` | v1.72.0 (2026-11-23) | Fallback if JSON is needed | Logs are marked "stable". `plogotlp.ExportRequest.UnmarshalProto/UnmarshalJSON` handles OTLP JSON quirks. Brings `json-iterator`, grpc and featuregate. |
| `pressly/goose/v3` | v3.30.2 (2026-11-25) | Keep (MySQL); keep with caveats (CH) | The CH version table is `ENGINE = MergeTree()`, rollback is `ALTER … DELETE … mutations_sync=2`, and there is no `ON CLUSTER` ([clickhouse.go](https://github.com/pressly/goose/blob/main/internal/dialects/clickhouse.go)). For MySQL, use `lock.NewMySQLTableLocker` (30 s lease). MySQL DDL commits implicitly, so a "transactional" migration with DDL is not atomic: keep one DDL per file. golang-migrate (v4.20.1) has `x-cluster-name`, but marks cluster mode "not officially supported" ([README](https://github.com/golang-migrate/migrate/blob/master/database/clickhouse/README.md)). |
| `testcontainers-go` (+mysql, clickhouse, redis, compose modules) | v0.45.0 (2026-11-05) | Keep | `Run(ctx, img, …)` and `testcontainers.CleanupContainer(t, c)`. Each package's test binary is a separate process, so containers are per package unless you use `WithReuseByName` or a session id ([test_session_semantics.md](https://github.com/testcontainers/testcontainers-go/blob/main/docs/features/test_session_semantics.md)). Ryuk reaps leftovers. Observed: `redis:8.6.9` was ready in 7.0 s, including the Ryuk start. |
| `modernc.org/sqlite` | v1.64.0 (2026-12-01) | Keep (collector spool; CGO-free cross-compile) | Pin `modernc.org/libc` to exactly the version in sqlite's go.mod ("Fragile modernc.org/libc dependency", doc.go). CPU-bound work runs 1.3–2× slower than C, which does not matter for a spool. Set `SetMaxOpenConns(1)` for the writer, `_pragma=journal_mode(WAL)`, `_pragma=busy_timeout(5000)` and `_txlock=immediate`. |
| `pgregory.net/rapid` | v1.3.0 (2026-03-30) | Keep | Has `rapid.MakeFuzz` (bridges to `go test -fuzz`) and `StateMachineActions` for model-based tests of cursor/spool/outbox state. |
| `google/go-cmp` | v0.7.0 (2025-01-14) | Keep; stable, rarely released | "Intended to only be used in tests… may panic". Use `cmpopts.IgnoreFields`/`EquateApproxTime` for timestamps. |
| `starfederation/datastar-go` | v1.2.2 (2026-06-02) | Keep for the UI phase | v1 is final (v1.0.0 → v1.2.2). Go 1.24+. Render `html/template` into a buffer, then call `sse.PatchElements(buf.String())`. Avoid `PatchElementf` with user data, because it is a plain format string with no escaping. |
| `approvals/go-approval-tests` | v1.17.0 (2026-12-02) | Keep | The library LGWT uses in [Templating](https://github.com/quii/learn-go-with-tests/blob/main/html-templates.md) (`approvals.VerifyString`). Use `UseFolder("testdata")` and the CI reporter. Scrub timestamps and ids before verifying. |

## 3. Findings with citations

**ClickHouse inserts.** In 26.2 both defaults changed: `async_insert` became true and `deduplicate_insert` became `enable` "for all sync and async inserts". `insert_deduplication_token` is "tracked per partition", and only the newest `replicated_deduplication_window` blocks (default 10000) within `replicated_deduplication_window_seconds` (default 3600) are remembered ([MergeTreeSettings.cpp](https://raw.githubusercontent.com/ClickHouse/ClickHouse/master/src/Storages/MergeTree/MergeTreeSettings.cpp)). With the async default, the server can coalesce inserts from several clients. How a token behaves inside a coalesced async flush is **unverified**; that is the reason to force `async_insert=0`. I could not run the planned live ClickHouse/MySQL dedup check: the sandbox Docker disk was full ("no space left on device").

**ClickHouse cluster DDL.** The `Replicated` database engine "supports replication of metadata via DDL log being written to ZooKeeper and executed on all of the replicas" ([docs](https://clickhouse.com/docs/reference/engines/database-engines/replicated)), so it removes the need for `ON CLUSTER` in migrations. Whether it auto-converts a goose `MergeTree` version table is **unverified**.

**OTLP/HTTP** ([specification.md](https://github.com/open-telemetry/opentelemetry-proto/blob/main/docs/specification.md)):
- Success is 200 with a protobuf response, and `partial_success` is left unset when everything was accepted.
- Permanent bad data is 400. Overload is 429/503, optionally with `Retry-After`.
- Clients may gzip, signalled by `Content-Encoding: gzip`.
- Responses are capped at 4 MiB.
- The spec accepts duplicates on retry as "a deliberate choice", so dedup is Lucius's job.

**Redis Streams** ([xadd.json](https://github.com/redis/redis/blob/unstable/src/commands/xadd.json), [xreadgroup.json](https://github.com/redis/redis/blob/unstable/src/commands/xreadgroup.json), [XADD docs](https://github.com/redis/docs/blob/main/content/commands/xadd.md)):
- `IDMP` arrived in 8.6.0. A duplicate "returns the ID of the original entry", and the retention window is tuned with `XCFGSET key IDMP-DURATION s IDMP-MAXSIZE n`.
- `CLAIM` arrived in 8.4.0.
- `MAXCOUNT`/`MAXSIZE` arrived in 8.10.0.
- Current images include `redis:8.12.1`.

**Image pins** (Docker Hub today):
- `mysql:lts` now points to **9.7**, and `8.4` is 8.4.13. Pin `mysql:8.4.13`, or decide deliberately to move to 9.7 LTS.
- ClickHouse latest is 26.11. That .3/.8 releases are LTS is **unverified**.

**Learn Go with Tests.**
- [Scaling acceptance tests](https://github.com/quii/learn-go-with-tests/blob/main/scaling-acceptance-tests.md) follows Farley's "Specification → DSL → Driver → System". Its layout:
  - `specifications/` holds interfaces and `XSpecification(t, driver)` functions.
  - `adapters/<x>/driver.go` holds the drivers.
  - `cmd/<bin>/…_test.go` holds the acceptance tests, which start the binary (Docker via testcontainers) and plug in a driver.
  - `domain/` is reused by the same spec through adapter funcs.
  - Slow tests are gated with `if testing.Short() { t.Skip() }` and run from Makefile `test` / `unit-tests` targets.
- [Working without mocks](https://github.com/quii/learn-go-with-tests/blob/main/working-without-mocks.md):
  - Contracts take the form `type XContract struct{ NewX func() X }` with `Test(t)`, run from `inmemory_test` and from the real adapter's test.
  - Failures are injected with decorators around fakes.
  - Start with a fake, then "encode the assumptions you made against the fake into a contract", then build the real adapter against that contract.
  - Example repo: [go-fakes-and-contracts](https://github.com/quii/go-fakes-and-contracts).

## 4. Implications for Lucius

**Keep**
- All the listed libraries, native clickhouse-go, goose for MySQL, modernc sqlite in the collector, rapid, go-cmp, approvals and datastar-go.
- testcontainers for contract tests of the real adapters.

**Change**
1. Ingest returns **200** plus an `ExportLogsServiceResponse` (not 202), and maps errors to the OTLP retry table. The collector's own retry logic should follow the same table.
2. The worker sets these on every insert:
   - `Settings{"async_insert":0, "insert_deduplication_token":batchID}`
   - an explicit `max_execution_time`
   - a context deadline
   - one `Send()` per batch, with no `Flush()`
3. Do not treat Keeper dedup as the replay guarantee. Add a version column, e.g. `ReplacingMergeTree(ingested_at)` keyed on event id, and test replay that happens after the 1-hour window.
4. go-redis setup:
   - `ContextTimeoutEnabled: true` on the client.
   - `Block` always set explicitly.
   - The relay uses `XADD IDMP lucius-relay <outbox_id>`, and Redis is pinned to ≥ 8.6.
5. Use `proto/slim/otlp` rather than `proto/otlp`.

**Add**
- Contract tests for each port:

  | Port | Fake | Real adapter |
  |---|---|---|
  | `Spool` | in-memory | sqlite |
  | `Outbox` | in-memory | MySQL |
  | `Stream` | channel fake | Redis |
  | `EventStore` | slice | ClickHouse |

- The Redis contract should cover redelivery-after-idle and the `WithDeleted` case.
- Use `rapid` state machines for cursor rotation/truncation, and a `MakeFuzz` target for the JSONL parser.
- Use Go 1.25+ `testing/synctest` for backoff and idle-claim timing without sleeps.
- Keep a custom goose store (`WithStore` + `DialectCustom`) or a `Replicated` DB plan ready for the 2-replica phase.
- Add a CI job to free disk space or prune images before pulling. CH plus MySQL images are several GB, and that is what blocked my experiment here.

**Recommended test layout**
```
specifications/        # ingest_spec.go, report_spec.go: behaviour only, interfaces for drivers
internal/domain/...    # normaliser, analysers; unit tests + same specs via adapter funcs
internal/ports/        # Spool, Outbox, Stream, EventStore interfaces + *Contract types
internal/adapters/{inmemory,sqlite,mysql,redis,clickhouse}/   # each *_test.go runs the Contract
internal/testinfra/    # pinned images, Keeper XML, container helpers (t.Helper, CleanupContainer)
cmd/{collector,ingest,relay,worker,lucius}/   # acceptance tests: compose stack + driver
testdata/              # JSONL fixtures, *.approved.md, fuzz corpus
```
- Gate tiers with `testing.Short()`, matching LGWT. Use a `//go:build acceptance` tag only for tests that need the full compose stack, so `go test ./...` stays runnable with only Docker installed.
- Proposed `mise.toml` tasks ([mise tasks](https://mise.jdx.dev/tasks/toml-tasks.html)):

  | Task | Command |
  |---|---|
  | `test:unit` | `go test -short ./...` |
  | `test:contract` | `go test -run Contract ./internal/adapters/...` |
  | `test:acceptance` | `docker compose up -d --wait && go test -tags acceptance ./cmd/...` |
  | `test:fuzz` | `go test -fuzz=FuzzParse -fuzztime=60s ./internal/domain/jsonl` |
  | `test` | depends on unit + contract |

## 5. Open questions
- Does the 1-hour dedup window matter for Lucius? Decide whether replay-from-MySQL must be idempotent purely through ReplacingMergeTree.
- Does Claude Code or Codex export OTLP/JSON by default? If so, switch the decoder to pdata.
- How does the token behave on multi-block inserts, and with async inserts? Run the experiment in `/tmp/lucexp/exp_test.go` once Docker has disk space.
- MySQL 8.4 vs 9.7 LTS.
- Does goose's version table work inside a `Replicated` database?
