# Self-hosted on a private network, no cloud services

One owner runs Lucius on their own server and opens it in a browser on their laptop or another authorised device over Tailscale. No public endpoint or managed hosting.

## First release (amended 31 December 2026)

Both daily omp sources run in separate sandboxes on the same server. Start with one Go process and the existing in-memory analysers. Requiring a collector, two databases and a queue before the first useful finding would delay feedback on what to build.

Real files stay in their guests. The owner runs Lucius inside the sandbox that produced the sessions and points it at an approved session directory. Lucius reads the files in place and never writes to them. Start with the personal sandbox. Add the work sandbox only if the owner is permitted to combine its data with personal usage. A source filter is not access control.

No operating-system confinement around Lucius. The owner builds and runs it, only on a private network, and agents in the same sandbox can already read these files. The accepted risk: only Lucius's own code keeps it read-only and inside the chosen directory, and it follows symlinks to files outside. Revisit this if Lucius gets a public endpoint, other users or untrusted session files.

How one view combines sources from two sandboxes is still open. Copying transcripts, mirroring files or giving Lucius wider access is not a fallback. Never serve or log raw session content.

## Later collection

Docker Compose remains the deployment plan for durable collection, not a prerequisite for reading files. Revisit it when remote sources, retention or measured refresh cost justify more than reading files in place. Sessions from the owner's laptop can wait for that collector.

## Consequences

- Refresh replaces the in-memory view, so repeated reads do not add another copy of a session. There is no archive of deleted files.
- With the later stack, back up MySQL through Backrest to B2. ClickHouse is rebuilt from raw batches ([ADR-0002](0002-mysql-records-clickhouse-analytics.md)).
- Agents never deploy to the sandbox host. The owner runs host checks and deployment steps.
