# Lucius

Lucius is a self-hosted advisor for individuals running interactive or autonomous agent harnesses. The goal is to spot what deserves attention, explain it with evidence and measure whether a configuration change helped.

Named after Lucius Fox, who picks the right gear for each job and manages the budget.

## Available today

`lucius report` reads local omp session files. It reports usage, context, harness calls, tool errors, request end reasons, reasoning effort and session costs. Output is JSON by default, or a table for reading in a terminal.

```sh
lucius report --local ~/.omp/agent/sessions --since 7d --format table
```

## First web release (planned)

Open a private page to see findings first, then an overview and the sessions behind them. Start with one approved directory and one useful finding. Combine sources with filters and show when each was last read. Read-only access discovery comes before building the page. The collector and databases can wait.

See [architecture decisions](docs/adr/) and the [glossary](GLOSSARY.md).

## Development

Build and try the CLI with [mise](https://mise.jdx.dev/). No running database is required.

```sh
mise install
mise run build
bin/lucius report --local specifications/testdata/omp/happy-path/sessions --format table
mise run check          # what CI runs
```

For storage work, Docker Compose starts MySQL 8.4 and ClickHouse 26.8 with embedded Keeper:

```sh
cp .env.example .env    # then set the MySQL and ClickHouse passwords
mise run stack:up
```

Tests come in tiers:

| Task | Runs | Needs |
|---|---|---|
| `mise run test:unit` | every test except `TestAcceptance*`, under `-short` | Go |
| `mise run test:acceptance` | only the `TestAcceptance*` specifications, through the built `lucius` binary | Go |
| `mise run test:property` | only the `TestProperty*` tests, with 10,000 generated cases each (`test:unit` runs them with 100) | Go |
| `mise run test:contract` | `*Contract*` suites, against fakes and real stores | Docker |
| `mise run test` | everything above | Docker |

Acceptance tests are named `TestAcceptance…` and run a specification from `specifications/` through a driver. Property tests are named `TestProperty…` and use [rapid](https://pkg.go.dev/pgregory.net/rapid); a failing one writes its shrunk input under `testdata/rapid/` (ignored by git). Tests that start containers skip themselves under `-short`. Fixtures are synthetic; see [`testdata/omp/README.md`](testdata/omp/README.md).

`mise tasks` lists the other tasks.

## Project history

This repository preserves the development history of Lucius, including merge structure and original authorship. Before publication, the maintainer replaced private usage measurements with synthetic examples, removed identifying details and rewrote references to earlier reviews. Signatures on the migrated commits attest to these sanitised versions, not the original commits.

## License

Lucius is licensed under the [Apache License, Version 2.0](LICENSE). See [third-party notices](THIRD_PARTY_NOTICES.txt) for software included in the CLI.
