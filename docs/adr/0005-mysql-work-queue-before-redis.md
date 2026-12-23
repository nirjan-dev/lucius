# The first queue is a MySQL table; Redis Streams is an option behind the same interface

This applies to the later ingest pipeline. The [first web release](0001-self-hosted-compose-stack.md) has no queue.

Ingest writes the raw batch and a work item in one MySQL transaction. Workers claim work items with `SELECT … FOR UPDATE SKIP LOCKED` and a lease, write to ClickHouse, then mark them done, or dead-letter them after a set number of attempts. A reconciler re-queues raw batches that are missing from ClickHouse. If delivery needs a second queue, the work table becomes an outbox: a relay publishes batch ids to Redis Streams with `XADD IDMP`, and workers read a consumer group. Both implementations would have to pass the same queue contract tests.

Redis first would add a stateful service, and a window where an acknowledged write isn't yet on disk, before the first end-to-end run, while MySQL already provides a durable queue. Each hop between stores can lose an acknowledged write on a crash, so completeness comes from the reconciler, not from the queue.

## Considered options

- **Redis Streams only, no outbox:** the weakest durability, and replay data would live outside a transactional store. Rejected.
- **Outbox plus Redis from the start:** defer until the extra service solves a demonstrated delivery problem.
