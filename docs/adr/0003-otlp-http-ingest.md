# One ingest protocol: OTLP over HTTP with protobuf

When a source needs to ship data, it sends OTLP/HTTP protobuf logs to one endpoint. [Reading files in place](0001-self-hosted-compose-stack.md) needs no ingest endpoint. The omp collector maps session entries to OTLP log records; Claude Code and Codex later send their native OTLP to the same endpoint. Ingest replies `200` with an `ExportLogsServiceResponse` only after the raw batch is committed to MySQL, and uses only 408, 429, 502, 503 and 504 for failures the sender should retry, because the OTLP specification requires this and native exporters drop data on any other status.

## Considered options

- **A custom JSON API:** simpler for the collector, but a second protocol to maintain once native harnesses arrive.
- **`202 Accepted`:** rejected because it isn't OTLP-compliant.

## Consequences

- The collector sends an `Idempotency-Key` per batch. Native exporters send none, so their batches are identified by a hash of the body.
- OTLP/JSON isn't accepted.
