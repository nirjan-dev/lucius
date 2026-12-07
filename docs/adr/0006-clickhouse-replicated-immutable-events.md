# ClickHouse: replicated from day one, immutable events, two layers of deduplication

One ClickHouse 26.8 LTS server runs with embedded Keeper. The database uses the `Replicated` engine and tables use `ReplicatedReplacingMergeTree`, so the later 3-Keeper, 2-replica failure drills need no schema change. Events are immutable: one row per harness event, with a deterministic `event_id` in `ORDER BY`, partitioned by the month of the event's own time. Nothing is updated by re-inserting a row (Langfuse moved away from that). Duplicates are stopped twice:

1. One insert per raw batch with `insert_deduplication_token` set to the batch id and `async_insert=0`, with `replicated_deduplication_window_seconds` raised from 1 hour to 7 days.
2. `ReplacingMergeTree` on `event_id`, and reports read with `FINAL`, for replays older than the window.

## Consequences

- Fact tables set `fsync_after_insert=1`. All times are `DateTime64(3, 'UTC')` and the server runs in UTC.
- Large text never enters fact tables; only sizes and token counts do.
- goose's ClickHouse dialect has no `ON CLUSTER`; the `Replicated` database engine replicates schema changes instead.
