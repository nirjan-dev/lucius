# Lucius

Lucius reads my coding-agent sessions and tells me what to change: how context gets spent, which model and effort suit each role, which skills earn their place, which errors keep coming back, and which subscriptions pay off. Every recommendation comes with its evidence, and every change I apply gets measured afterwards.

Named after Lucius Fox, who picks the right gear for each job and manages the budget.

Status: Phase 0. The stack and phases are decided in [`docs/adr/`](docs/adr/); terms are in [`GLOSSARY.md`](GLOSSARY.md). Private for now.

## Development

Needs [mise](https://mise.jdx.dev/) and Docker.

```sh
mise install
cp .env.example .env    # then set the MySQL and ClickHouse passwords
mise run stack:up       # MySQL 8.4 and ClickHouse 26.8 with embedded Keeper
mise run check          # what CI runs
mise run build && bin/lucius version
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
