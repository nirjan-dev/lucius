# Server-rendered web UI with html/template and Datastar

Use Go `html/template` embedded in the binary. Add Datastar when an interaction needs it. No single-page app or Node build. Grafana is for operating the stack, not the product UI.

## Release order (amended 23 December 2026)

Bring the web UI forward. The original CLI-only phase delayed feedback until after the ingest pipeline. `lucius report` already provides JSON and table output; keep it as a way to check the numbers. A Markdown report is not a prerequisite.

Start with one useful finding from one [approved local source](0001-self-hosted-compose-stack.md). Show what deserves attention, the evidence and its limitations, and what to investigate next. Say when the data is insufficient. An overview supports that decision; opening individual sessions is for investigation, not the starting screen.

For daily use, combine approved sources by default, allow filtering by source and period, and show freshness per source. Distinguish unavailable or stale data from no activity. Let actual use determine the next comparisons, session details and experiments.

## Considered options

- **templ with htmx:** the fallback if Datastar's smaller ecosystem gets in the way.
- **A Nuxt single-page app:** a second language, a build chain and a JSON API to maintain.
