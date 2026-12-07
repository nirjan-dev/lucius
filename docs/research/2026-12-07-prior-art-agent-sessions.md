# Prior art: coding-agent session analytics via OTel / ClickHouse (2026-12-07)

Sources pinned: omp `can1357/oh-my-pi` main @ `5499cf3` (2026-12-07, v19.4.8); Codex `openai/codex` main (2026-12-07); `open-telemetry/semantic-conventions-genai` main (2026-12-07); `ClickHouse/tokenomics-viewer` @ `119f4a4` (2026-10-11). Claude Code docs (code.claude.com) returned 403 to direct fetch; Claude Code facts below come from search-indexed doc snippets plus third-party captures verified against live 2.1.304/2.1.319. Those are marked [secondary].

> **Correction (checked against a real omp 19.1.1 session file, 2026-12-07):** the JSONL already carries per-request `contextSnapshot` with `promptTokens`, `nonMessageTokens`, `toolSchemaTokens` and `compactionEpoch`. So the "context attribution: no" and "tool schema tokens: no" cells for omp JSONL in §2.6 are wrong at that coarse level. Only the finer split (system prompt, skills, instruction files) needs the omp extension.

## 1. TL;DR
- **omp ships native OTLP now** (http/protobuf only, opt-in via `OTEL_EXPORTER_OTLP_*`). It emits GenAI-semconv spans `invoke_agent` / `chat` / `execute_tool` with tokens (cache read and write), cost, effort, compaction and helper-call tags (`omp.gen_ai.oneshot.kind`), and subagent nesting. It still does **not** export per-request context attribution, compaction tokens before and after, model role, or history. **Keep the JSONL collector as the omp source of truth.**
- **omp already has `omp stats`** (`packages/stats`, MIT): it parses JSONL into SQLite and covers cost, cache rate and savings, TTFT, errors, tools, **subscription-window (quota) insights from `agent.db` `usage_history`**, frustration, and the "Gain" view. This is the closest existing tool for omp. Lucius must go further than it: cross-machine data, experiments, and before/after measurement.
- **ClickHouse/tokenomics-viewer** (ISC, last commit 2026-10-11) is a local ClickHouse dashboard that supports omp, Claude Code, Codex and 7 more harnesses. It has an effort diagnostics table and shallow "recommended actions", and no closed loop. Its ClickHouse import protocol ("data first, global generation marker last; never rely on ReplacingMergeTree merges or FINAL") is worth copying.
- **cctrace** (Go, Apache-2.0) uses the same split that Lucius plans: OTLP for live tokens and cost, JSONL sync for content and tool calls. The README says "neither is sufficient alone". It stores in TimescaleDB with PGMQ.
- **GuanceCloud obs-agent-connector**: a Go collector plus an omp JS extension. Its main lesson is how to link subagents correctly (`task:subagent:lifecycle`, `parentToolCallId`). It also shows a known flaw: no replay after a crash.
- **Context attribution** (system prompt / tool schemas / skills / instruction files / messages) is exported natively by **no harness**. omp computes it in-process: `ExtensionContext.getContextBreakdown()`. A ~30-line omp extension can persist it into the JSONL with `pi.appendEntry(...)`, and the existing collector then picks it up.
- **Token semantics differ.** Claude Code `input_tokens` excludes cache tokens. omp and the semconv `gen_ai.usage.input_tokens` include them. omp uses `gen_ai.usage.cache_creation.input_tokens`, while the current semconv name is `gen_ai.usage.cache_write.input_tokens`. Normalise per harness in the worker.
- **Privacy:** Claude Code and omp redact content by default. **The Codex `codex.tool_result` log record always carries `arguments` and an output preview**, and only `max_bytes` bounds it. Bound or strip it at ingest.
- GenAI semconv is still **Development** status and now lives in a separate repo. Pin the attribute names you depend on.

## 2. Findings

### 2.1 omp native telemetry
- Bootstrap: `packages/coding-agent/src/telemetry-export.ts`. Export runs only when a signal has an endpoint. It supports only `http/protobuf`. You can turn it off with `telemetry.otlpExportEnabled:false` or `OTEL_SDK_DISABLED`. Source: [telemetry-export.ts](https://github.com/can1357/oh-my-pi/blob/main/packages/coding-agent/src/telemetry-export.ts), [env docs §11](https://github.com/can1357/oh-my-pi/blob/main/docs/environment-variables.md).
- Spans: [`packages/agent/src/telemetry.ts`](https://github.com/can1357/oh-my-pi/blob/main/packages/agent/src/telemetry.ts):
  - Hierarchy: `invoke_agent` > `chat {model}` / `execute_tool`, plus `handoff` and `judgment`.
  - Chat attributes: `gen_ai.usage.input_tokens` (= input + cacheRead + cacheWrite, line ~1500), `cache_read`, `cache_creation`, `reasoning.output_tokens`, `omp.gen_ai.request.reasoning.effort`, `omp.gen_ai.request.available_tools` (names only), `omp.gen_ai.cost.estimated_usd`, `omp.gen_ai.oneshot.kind`, `omp.gen_ai.judgment.purpose`, gateway ids, and `openai.*.service_tier`.
  - Root spans inherit `TRACEPARENT`.
- `oneshot.kind` values found in source:
  - `compaction_summary`, `compaction_short_summary`, `compaction_native`, `branch_summary`, `handoff`
  - `eval_completion`, `skill_description`, `job_widget`
  - Search: `grep -rn oneshotKind packages`.
- Subagents: `task/executor.ts` ~L5686 derives child telemetry so that child spans "nest under the parent's active execute_tool span". Workers bridge spans to the main tracer through `thread/services/telemetry-remote.ts`. Note: the README of the third-party telemetry.dev extension says subagents appear as separate sessions. That applies to that extension, not to native spans.
- Metrics and logs: `telemetry-export-otlp.ts`.
  - Metrics: `gen_ai.client.token.usage`, `omp.agent.chat.cost.estimated_usd`, plus runs, steps, chat and tool calls and durations, and errors.
  - Logs: one `omp.agent.run.completed` record per run with totals and tool coverage, and `omp.log` application logs.
- Content capture: `OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT` = none (default) / `summary` / `full`. `full` adds `gen_ai.system_instructions` and `gen_ai.input.messages`. `gen_ai.tool.definitions` is defined but never set, so tool schemas are never exported.
- Delivery is in-memory batch export with a flush timer and a shutdown budget. Nothing is spooled to disk, so if the endpoint is down the data is lost [INFERENCE from the BatchSpanProcessor/BatchLogRecordProcessor use].

### 2.2 omp JSONL is richer (source: [docs/session.md](https://github.com/can1357/oh-my-pi/blob/main/docs/session.md))
- `model_usage`: every side-channel call with `purpose` (title, recap, `compaction:remote|soft|handoff|advisor`, judgment `find`/…), `role`, usage with cost, `duration` and `ttft`.
- `compaction`: `tokensBefore`, `tokensAfter`, `method`.
- `session_init`: `systemPrompt` blocks, `tools` (names), `modelRole`, `resolvedModel`, `perCallThinkingLevel`, `compactionThreshold`, `skills`, `mountedTools`.
- Plus `model_change`, `thinking_level_change`, `service_tier_change`, `custom` (`system-prompt-digest`, `tool_execution_start`, `session_exit`).
- Context breakdown: `session/context-usage.ts` defines the categories `systemPrompt|systemContext|systemTools|instructionFiles|skills|messages`. Extensions can read it through `ExtensionContext.getContextBreakdown()` ([types.ts L883](https://github.com/can1357/oh-my-pi/blob/main/packages/coding-agent/src/extensibility/extensions/types.ts)) and write their own namespaced `custom` entries with `appendEntry(customType, data)`.

### 2.3 Claude Code ([monitoring docs](https://code.claude.com/docs/en/monitoring-usage); details [secondary]: [nijave claude-code.md](https://github.com/nijave/otel-agent-trace-connector/blob/main/docs/harnesses/claude-code.md), [KubeRocketCI events spec](https://github.com/KubeRocketCI/claude-code-telemetry/blob/main/spec/02-events.md))
- Metrics: `claude_code.token.usage{type=input|output|cacheRead|cacheCreation}` and `claude_code.cost.usage`.
- Log events:
  - `api_request`: model, `cost_usd`, `input_tokens` (excludes cache), `cache_read_tokens`, `cache_creation_tokens` (newer changelog adds 5m/1h split [unverified]), `duration_ms`, `speed`, `effort`, `query_source` (`repl_main_thread`, `compact`, subagent name), `request_id`, `agent_id`, `parent_agent_id`.
  - Also: `api_error`, `tool_result`, `tool_decision`, `user_prompt`, `assistant_response`, `compaction` (`pre_tokens`/`post_tokens`), `skill_activated`, hooks, MCP.
- Traces (beta; needs `CLAUDE_CODE_ENHANCED_TELEMETRY_BETA=1`): `claude_code.interaction` / `llm_request` / `tool`.
  - Spans carry tokens and `effort` but no cost.
  - In 2.1.319, the `api_request` log record joins its span by TraceId and `request_id`.

### 2.4 Codex ([codex-rs/otel](https://github.com/openai/codex/tree/main/codex-rs/otel), [config reference](https://developers.openai.com/codex/config-reference))
- `[otel] exporter|trace_exporter|metrics_exporter`, all default `none`.
- `codex.sse_event` (`response.completed`): `input_token_count`, `output_token_count`, `cached_token_count`, `reasoning_token_count`, `tool_token_count` (= total), `model_reasoning_effort`.
- `codex.turn_cost`: `usage.estimated_usd` per turn, `speed`, `reasoning_effort`. Logs only.
- `codex.conversation_starts`: `context_window`, `auto_compact_token_limit`, `reasoning_effort`.
- Subagents: a `multi_agent` spawned trace event carries `root_thread_id`, `child_thread_id` and `parent_turn_id`. `codex.agent_response` has `parent.conversation.id`.
- `codex.skill_invocation`. No cache-write field: OpenAI does not bill a cache write. Compaction appears only as a ResponseItem kind label; there is no tokens before/after [checked in the otel crate only].

### 2.5 GenAI semconv ([repo](https://github.com/open-telemetry/semantic-conventions-genai))
- Status: Development. Moved out of `semantic-conventions`.
- Usage attributes: `gen_ai.usage.{input,output}_tokens`, `cache_read.input_tokens`, `cache_write.input_tokens`, `reasoning.output_tokens`, plus per-modality variants. Request attribute: `gen_ai.request.reasoning.level`.
- Anthropic rule: `input_tokens = input + cache_read + cache_write` ([anthropic.md](https://github.com/open-telemetry/semantic-conventions-genai/blob/main/docs/gen-ai/anthropic.md)).

### 2.6 Field table: can native OTLP replace JSONL?

| Need | omp native OTLP | omp JSONL | Claude Code OTLP | Codex OTLP |
|---|---|---|---|---|
| tokens per request incl. cache r/w | yes (chat span) | yes | yes (`api_request`) | read only (`sse_event`) |
| cost | yes (span attribute, if priced) | yes (`usage.cost`) | yes (`cost_usd`) | per turn (`turn_cost`) |
| effort | yes | yes (`thinking_level_change`) | yes (`effort`) | yes |
| model role | no | yes (`session_init.modelRole`, `model_usage.role`) | partial (`query_source`) | no |
| helper-call purpose | partial (`oneshot.kind`, judgment purpose) | yes (`model_usage.purpose`) | yes (`query_source`) | partial |
| compaction event and tokens | span tag only, no tokens | yes (`tokensBefore`/`After`, `method`) | yes (`pre_tokens`/`post_tokens`) | no |
| compaction threshold | no | yes (`session_init`) | no | yes (`auto_compact_token_limit`) |
| parent/subagent link | yes (span nesting) | yes (session files and sidecars) | yes (`agent_id`, `parent_agent_id`) | yes (thread ids) |
| context attribution (system / tools / skills / messages) | **no** | **no** (extension needed) | no | no |
| tool schema tokens | no (names only) | no (names only) | no | no |
| history backfill / replay | no | yes | no | no |
| durability when collector is down | lost | file on disk | lost | lost |

## 3. Implications for Lucius
**Keep**
- JSONL collector for omp, with cursor, spool and idempotency. Native OTLP lacks role, compaction tokens, threshold, full helper purpose and backfill. cctrace and tokenomics both concluded JSONL is necessary.
- Per-file cursor plus tail hash. tokenomics uses the same guard (device/inode, tail hash, prefix samples) and re-epochs on rewrite.

**Change**
- Normalise tokens to semconv meaning at the worker: `input_total` includes cache. Claude Code's `input_tokens` must have its cache fields added. Store raw provider fields too.
- Do not rely on `ReplacingMergeTree` merges or `FINAL` for report correctness. Copy tokenomics' "data first, manifest/generation marker last, readers pin generation" protocol ([CLICKHOUSE_IMPORT_FRONTIER.md](https://github.com/ClickHouse/tokenomics-viewer/blob/main/docs/CLICKHOUSE_IMPORT_FRONTIER.md)). Alternatively, query with dedup by logical event key (request id / entry id).

**Add**
- A tiny omp extension, `dev.nirjan.lucius.context`: on `turn_start` / `before_provider_request`, call `getContextBreakdown()` and `appendEntry`. This is the only path to per-request attribution, including tool-schema tokens.
- Collect omp `agent.db` `usage_history` (quota snapshots) for plan/quota ROI. omp-stats `usage-windows.ts` shows the derivation. tokenomics wrongly says omp has no quota data: the data lives in `agent.db`, not in the transcripts.
- Optionally enable omp native OTLP into the same ingest as a second, live signal. Reconcile it against JSONL as a drift check on parser correctness.
- At ingest, strip or limit the Codex `tool_result.arguments` and `output`. Default omp capture to `none` and keep Claude Code's `OTEL_LOG_USER_PROMPTS`, `OTEL_LOG_ASSISTANT_RESPONSES`, `OTEL_LOG_TOOL_DETAILS`, `OTEL_LOG_TOOL_CONTENT` and `OTEL_LOG_RAW_API_BODIES` unset. Do not use the omp `summary` mode: it emits bounded message excerpts.

**Redundancy / integrate instead**
- `omp stats`: already gives cost, cache and quota-window dashboards for one machine. Lucius should not rebuild these views first; its gap is multi-machine data and experiments.
- tokenomics-viewer: ClickHouse plus omp, recommendations without measurement. Reuse its pricing catalog ideas.
- ccusage ([ccusage.com](https://ccusage.com/)): lists `pi-agent`; omp support is unverified.
- None of these does recommend → apply → measure with experiments.

Other prior art:
- [cctrace](https://github.com/WeDataLab-AI-Lab/cctrace) (Go, OTLP plus JSONL).
- [GuanceCloud omp](https://github.com/GuanceCloud/obs-agent-connector/blob/main/docs/product-research/omp.md): copy its subagent linking.
- [telemetry.dev omp extension](https://github.com/telemetry-dev/telemetry/blob/main/packages/omp/README.md) (MIT, SaaS).
- [darrenCWJ/claude-telemetry](https://github.com/darrenCWJ/claude-telemetry): a toy OTel collector, ClickHouse and Grafana stack.
- [KB1SLN agent-observability](https://github.com/KB1SLN-Labs/agent-observability): Prometheus, Loki and Grafana.
- ClickHouse has no first-party Claude Code or Codex ClickStack guide (searched clickhouse.com/blog and docs). The closest are [LLM observability with ClickStack](https://clickhouse.com/blog/llm-observability-clickstack-mcp) and tokenomics-viewer under the ClickHouse org.

## 4. Open questions
- Will omp keep `cache_creation` or rename to semconv `cache_write`? Pin by omp version.
- Should the omp context extension write on every request? Breakdown is tokenizer-estimated, not provider-reported: validate it against `usage.input`.
- Claude Code: confirm the `cache_creation_5m/1h` split and the `llm_request.context` meaning by reading code.claude.com directly (blocked here with 403).
- Codex config key for the `tool_result` `max_bytes`: not found in the otel crate.
