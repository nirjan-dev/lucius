# Lucius

Lucius collects coding-agent sessions (omp first), answers questions about context use, models and effort per role, skills, errors and subscription plans, proposes config changes, and measures their effect. See the owner's planning notes for research and phase scope.

## Who writes what

This is a learning project: optimise for what the owner learns that is **new**, and finish everything else fast. Split work by learning value, not by kind of code. The owner decides in both cases.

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

Real session data stays on the machines that produced it. Fixtures under `testdata/` are synthetic: written by hand or generated, never copied from a real transcript, prompt, path or account.

## Checks

`mise run check` runs what CI runs. A change is done when it passes.

## Publishing

The owner commits on a `feat/*` branch in the sandbox; signing keys live only on their laptop laptop. To publish, hand over an mbox and a PR body for the owner to sign with `git am -S`, push and open as a draft PR, then verify and clean up: the steps are in the `signed-pr-handoff` skill.

## Agent skills

### Issue tracker

Issues and specs live in GitHub Issues for nirjan-dev/lucius. See `docs/agents/issue-tracker.md`.

### Triage labels

Default five-role vocabulary: needs-triage, needs-info, ready-for-agent, ready-for-human, wontfix. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: root `GLOSSARY.md` and `docs/adr/`, created when needed. See `docs/agents/domain.md`.
