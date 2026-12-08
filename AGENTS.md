# Lucius

Lucius collects coding-agent sessions (omp first), answers questions about context use, models and effort per role, skills, errors and subscription plans, proposes config changes, and measures their effect. See the owner's planning notes for research and phase scope.

## Who writes what

This is a learning project. The owner writes the **core** by hand:

- session parsing, and the collector's cursor and spool
- ingest, idempotency and delivery
- the MySQL and ClickHouse schemas and migrations
- analyser SQL and recommendation rules
- redaction

In the core, work as a **tutor and reviewer**: explain, point to docs, review the owner's code, and suggest the tests worth writing. Write core code only when the owner asks for code in that specific place.

Agents own the **plumbing**: Dockerfile, compose, mise tasks, CI, dashboard templates and CSS, API clients for external catalogues, generated structs, and fixtures the owner specifies.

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
