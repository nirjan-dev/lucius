# omp's session files, not its native OTLP, are the source of truth for omp

omp can export OTLP spans itself, but they lack model role, compaction tokens and threshold, full harness call purpose and older sessions, and they are buffered only in memory, so data is lost whenever ingest is down. The first release reads omp's session JSONL [in place](0001-self-hosted-compose-stack.md). The later collector will read the same files with a per-file cursor and a local SQLite spool. omp's native OTLP may be turned on later, only to cross-check the parser.

## Consequences

- Context attribution uses the JSONL `contextSnapshot` (`toolSchemaTokens`, `nonMessageTokens`, `promptTokens`). A finer split (system prompt, skills, instruction files) would need a small omp extension that writes `getContextBreakdown()` into the session file; those numbers are tokenizer estimates.
- The parser is tied to omp's file format and pinned by omp version in its tests.
