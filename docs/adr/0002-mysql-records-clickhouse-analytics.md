---
status: accepted
---

# MySQL for records and raw batches, ClickHouse for analytics

This decision covers durable collection. The [first web release](0001-self-hosted-compose-stack.md) needs neither store.

MySQL 8.4 holds everything that can't be regenerated: sources and their tokens, raw batches exactly as received, work items, experiments, findings, ratings, plans and config snapshots. ClickHouse holds the events derived from raw batches and is a rebuildable projection: any ClickHouse table can be dropped and replayed from MySQL. This replaces the earlier Postgres-only plan and reverses the 28 November decision to drop the ClickHouse comparison. Data volume alone doesn't justify ClickHouse. The split lets the owner practise running transactional and analytical stores together on a tool in daily use.

## Considered options

- **Postgres only** (the previous plan): simpler and one fewer service, but no MySQL or ClickHouse experience.
- **ClickHouse only:** no transactions for the work queue, idempotency keys or experiments.
- **Raw batches in object storage** (Langfuse's design): adds MinIO and a two-step write that can leave a stored object without a queued job.

## Consequences

- Raw batches are stored compressed in MySQL and must stay under `max_allowed_packet`; the collector caps batch size.
- Postgres depth from the learning plan moves to other projects.
