# Lucius

Lucius is a self-hosted advisor for individuals using interactive or autonomous agent harnesses (omp first). Prioritise actionable findings, then an overview, then individual sessions as evidence.

For planning or resuming work, read **Current plan** and **Release order** in the owner's planning ledger when available, then the active GitHub issue. Tracer bullet numbers are identifiers, not execution order. For deployment and web scope read ADRs [0001](docs/adr/0001-self-hosted-compose-stack.md) and [0008](docs/adr/0008-server-rendered-ui.md). The first web release uses existing Go analysis, not a new ingestion pipeline.

## Who writes what

Product needs and daily use determine what to build and when. Learning value guides technology, technique and who writes each part. Choose the simplest approach that serves the current product need; a learning topic alone does not schedule a feature. The owner decides in both cases.

**Learning work: the owner writes it.** Concepts the owner hasn't practised in this project yet:

- OTLP and protobuf: the Request ↔ log record round trip
- the HTTP ingest handler and its status codes, tested with `httptest`
- contract test suites: one interface, several stores
- the MySQL work queue: claim, lease, complete, dead letter
- ClickHouse schema, deduplication and `FINAL`
- idempotency end to end: keys, tokens, deterministic `event_id`
- the collector: file tailing, cursor, SQLite spool, fake clock
- SQL analysers checked against the Go reference, and golden files
- redaction

Here, work as a **tutor and reviewer**: frame the problem, ask the questions that expose its decisions, point to docs, and review. When the owner is stuck, give only the level asked for: a hint, an explanation, or code for one named spot. Once a concept has been practised, ask the owner whether it moves to practised work.

**Practised work: agents build it.** Concepts the owner has already practised here: table-driven tests and outside-in TDD with the acceptance spec, parsing session JSONL into domain types, in-memory aggregation and report sections, and fixtures, test inputs and generators. Plumbing belongs here too: Dockerfile, compose, mise tasks, CI, dashboard templates and CSS, API clients for external catalogues, and generated structs.

Build it in this order:

1. **Decide upfront.** Before writing code, list every decision the change needs (domain types and names, function boundaries, edge-case rules, error handling), offer options with tradeoffs, and get the owner's answers. Record each in the issue body. Domain names and `GLOSSARY.md` stay the owner's call: draft options, the owner picks.
2. **Tests first.** Extend the acceptance spec or the unit tests, and watch them go red for the right reason. Break the code on purpose to check that each new test catches what it should.
3. **Code to green**, then offer the refactors worth doing.
4. **Owner reviews** the diff before it is committed.

## Code layout

Before adding a package, read `docs/adr/0009-package-layout.md`: `adapters/` holds only ways users drive Lucius (CLI, HTTP servers, web UI) with their test drivers; harness parsing is domain; stores live under `storage/`. Production code imports domain types, never `specifications`.

## Data

Real sessions stay on the machines that produced them. Only an owner-run Lucius process inside the sandbox that produced the sessions may read an explicitly approved session directory, in place. Lucius must never write to it. Work data requires permission. If this is infeasible, stop for a decision; no raw copies, mirrors or broader access. The owner runs host checks and deployments.

Use synthetic data for access probes and fixtures under `testdata/`, never real transcripts, prompts, paths or accounts. For authorised real-data analysis, report aggregates privately to the owner. Use labelled synthetic examples in the repository, issues and pull requests, not personal measurements. Keep raw content out of logs, UI, issues and chat. Never open credential stores or `history.db`.

## Checks

`mise run check` runs what CI runs. A change is done when it passes. If unrelated Go files under `bin/` interfere with package discovery, use a temporary Go overlay providing a virtual `bin/go.mod` or a clean scratch worktree for committed checks. Leave the files in place.

## Publishing

The owner commits on a `feat/*` branch in the sandbox; signing keys live only on the owner's laptop. To publish, hand over an mbox and a PR body for the owner to sign with `git am -S`, push and open as a draft PR, then verify and clean up: the steps are in the `signed-pr-handoff` skill.

## Agent skills

### Issue tracker

Issues and specs live in GitHub Issues for nirjan-dev/lucius. See `docs/agents/issue-tracker.md`.

### Triage labels

Default five-role vocabulary: needs-triage, needs-info, ready-for-agent, ready-for-human, wontfix. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: root `GLOSSARY.md` and `docs/adr/`, created when needed. See `docs/agents/domain.md`.
