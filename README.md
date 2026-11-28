# Lucius

Lucius reads my coding-agent sessions and tells me what to change: how context gets spent, which model and effort suit each role, which skills earn their place, which errors keep coming back, and which subscriptions pay off. Every recommendation comes with its evidence, and every change I apply gets measured afterwards.

Named after Lucius Fox, who picks the right gear for each job and manages the budget.

Status: M0, design. Private for now.

## Development

Needs [mise](https://mise.jdx.dev/) and Docker.

```sh
mise install
cp .env.example .env    # then set POSTGRES_PASSWORD
mise run db:up
mise run check          # what CI runs
mise run build && bin/lucius version
```

`mise tasks` lists the other tasks.
