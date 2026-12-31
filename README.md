# Lucius

Lucius is a self-hosted advisor for individuals running interactive or autonomous agent harnesses. The goal is to spot what deserves attention, explain it with evidence and measure whether a configuration change helped.

Named after Lucius Fox, who picks the right gear for each job and manages the budget.

## Available today

`lucius report` reads local omp session files. It reports usage, context, harness calls, tool errors, request end reasons, reasoning effort and session costs. Output is JSON by default, or a table for reading in a terminal.

```sh
lucius report --local ~/.omp/agent/sessions --since 7d --format table
```

`lucius findings` takes the same options and prints only what deserves attention: long conversations, costly background features, a session that dominates cost, heavy tool definitions and instructions, and models whose requests often fail. Each finding shows its evidence, one change to try and what the data can't tell you. It also says which checks lacked the evidence to judge. The limits are starting points, not research results.

```sh
lucius findings --local ~/.omp/agent/sessions --since 30d --format table
```

To print both, use `lucius report --with-findings`.

## Install, upgrade or roll back

Lucius runs on Linux amd64. Pick a version from the [releases page](https://github.com/nirjan-dev/lucius/releases), set it on the first line and run:

```sh
VERSION=v0.1.0 sh -c '
  set -eu
  url="https://github.com/nirjan-dev/lucius/releases/download/$VERSION"
  mkdir -p ~/.local/bin
  dir=$(mktemp -d ~/.local/bin/.lucius.XXXXXX)
  cleanup() { rm -rf "$dir"; }
  trap cleanup EXIT
  cd "$dir"
  curl -fsSLO "$url/lucius-linux-amd64"
  curl -fsSLO "$url/SHA256SUMS"
  sha256sum -c SHA256SUMS
  chmod +x lucius-linux-amd64
  [ "$(./lucius-linux-amd64 version)" = "$VERSION" ] || { echo "unexpected version" >&2; exit 1; }
  mv lucius-linux-amd64 ~/.local/bin/lucius
  echo "installed lucius $VERSION"
'
```

Upgrading and rolling back are the same command with a different version. If any step fails, the `lucius` you already have stays in place. If your shell can't find `lucius` afterwards, add `~/.local/bin` to your `PATH`.

The checksum catches a damaged download. It doesn't prove who published the file, because it comes from the same release: installing Lucius means trusting GitHub and this repository.

## First web release (planned)

Open a private page to see findings first, then an overview and the sessions behind them. Start with one approved directory and one useful finding. Combine sources with filters and show when each was last read. Reviewing a terminal report on real sessions comes before building the page. The collector and databases can wait.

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
