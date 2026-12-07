# Server-rendered web UI with html/template and Datastar

The web UI is Go `html/template` with Datastar, embedded in the binary, with no single-page app or Node build. Phase 1 ships only `lucius report` (markdown); the web UI arrives with the advisor loop, which needs forms for experiments and ratings. Grafana is for operating the stack, not the product UI.

## Considered options

- **templ with htmx:** the fallback if Datastar's smaller ecosystem gets in the way.
- **A Nuxt single-page app:** a second language, a build chain and a JSON API to maintain.
