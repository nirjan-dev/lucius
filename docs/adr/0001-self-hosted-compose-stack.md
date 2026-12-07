# Self-hosted Docker Compose stack, no cloud services

Lucius runs as one Docker Compose stack on a private server reached over Tailscale. Development uses the same Compose file locally. Keeping session telemetry private and practising with MySQL, ClickHouse and queues favour self-hosting. A small VPS is an option only if public access becomes necessary.

## Consequences

- Backups are ours. Only MySQL needs one (a dump through the existing Backrest job to B2); ClickHouse is rebuilt from raw batches ([ADR-0002](0002-mysql-records-clickhouse-analytics.md)).
- Agents never deploy to the sandbox host. The owner runs the deploy steps.
