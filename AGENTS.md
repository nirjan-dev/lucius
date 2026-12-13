# Lucius

Lucius collects coding-agent sessions (omp first), answers questions about context use, models and effort per role, skills, errors and subscription plans, proposes config changes, and measures their effect. See the owner's planning notes for research and phase scope.

## Who writes what

This is a learning project: optimise for what the owner learns, and spend the owner's time on decisions, not typing. The **core** is:

- session parsing, and the collector's cursor and spool
- ingest, idempotency and delivery
- the MySQL and ClickHouse schemas and migrations
- analyser SQL and recommendation rules
- redaction

In the core, the owner does the **thinking work**: choosing which behaviours need tests, writing the first test of each new behaviour, design decisions (types, function boundaries, error handling), and the logic itself. Work there as a **tutor and reviewer**: frame the problem, ask the questions that expose its decisions, point to docs, and review. When the owner is stuck, give only the level asked for: a hint, an explanation, or code for one named spot.

Agents take the **boilerplate**, in the core too, once the owner has set the pattern: more cases for a test the owner designed, stubs and scaffolding that only make a test compile, imports, doc comments, renames, lint fixes, and test inputs or fixtures the owner specifies. To place a piece of work, ask whether writing it teaches a decision; if it does, it is the owner's.

Agents own the **plumbing**: Dockerfile, compose, mise tasks, CI, dashboard templates and CSS, API clients for external catalogues, and generated structs.

## Code layout

Before adding a package, read `docs/adr/0009-package-layout.md`: `adapters/` holds only ways users drive Lucius (CLI, HTTP servers, web UI) with their test drivers; harness parsing is domain; stores live under `storage/`. Production code imports domain types, never `specifications`.

## Data

Real session data stays on the machines that produced it. Fixtures under `testdata/` are synthetic: written by hand or generated, never copied from a real transcript, prompt, path or account.

## Checks

`mise run check` runs what CI runs. A change is done when it passes.

## Publishing

Commit on a signed `agent/*` branch with the maintainer’s GitHub App workflow, then open a draft PR. Changes under `.github/workflows/` need a human commit, because the App has no workflows permission.

## Agent skills

### Issue tracker

Issues and specs live in GitHub Issues for nirjan-dev/lucius. See `docs/agents/issue-tracker.md`.

### Triage labels

Default five-role vocabulary: needs-triage, needs-info, ready-for-agent, ready-for-human, wontfix. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: root `GLOSSARY.md` and `docs/adr/`, created when needed. See `docs/agents/domain.md`.
