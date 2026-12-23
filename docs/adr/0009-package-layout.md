# Adapters are only the ways users drive Lucius; harness parsing is domain

`adapters/` holds the delivery mechanisms users and clients drive Lucius through: the CLI, the web UI and the future ingest HTTP server. Each adapter package keeps its production code next to the acceptance-test driver for it, as in Learn Go with Tests. Reading a harness's session files is domain, not an adapter: what counts as a request, a harness call or a subagent link are domain rules. Stores (MySQL, ClickHouse, Redis, in-memory fakes) live under `storage/` and implement interfaces the domain declares where it uses them.

```text
adapters/cli/         flags, output formats, the CLI's JSON, its test driver
domain/usage/         requests, report totals; imports no harness package
domain/harness/omp/   omp session files to requests
storage/inmemory/     fakes; later storage/mysql, storage/clickhouse
specifications/       what Lucius does, run through drivers
```

## Considered options

- **"Adapter" in the hexagonal sense,** where stores and file formats are adapters too: rejected, because one folder would then mix things users touch with things Lucius calls, and the drivers belong only with the former.
- **One parser interface for all harnesses now:** deferred until a second harness exists. Formats differ in state carried across lines (repeated usage, running totals, resume after a cursor), so an interface shaped by omp alone would encode guesses.

## Consequences

- Production code never imports `specifications`: drivers return domain types, so the binary doesn't link `testing` or the fixtures.
- `domain/usage` never imports `domain/harness/*`; harness packages depend on it.
