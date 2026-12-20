# Presenting context use so it leads to decisions (2026-12-17)

Sources pinned (all checked 2026-12-17):
- omp `can1357/oh-my-pi` @ [`7f7ede0`](https://github.com/can1357/oh-my-pi/tree/7f7ede0c9f2e295c188d8b1979db120bf61d3109).
- Codex `openai/codex` @ [`16dc7ef`](https://github.com/openai/codex/tree/16dc7ef1e1e334790a685683969d64c4190d66e7).
- Claude Code `anthropics/claude-code` @ [`ffdfe9f`](https://github.com/anthropics/claude-code/blob/ffdfe9fa9d4611a6faddfbbfc16d3bdfaac3bf4c/CHANGELOG.md) (CHANGELOG only; the client is closed source).
- ccusage `ryoppippi/ccusage` @ [`7c35dbc`](https://github.com/ryoppippi/ccusage/tree/7c35dbcba051ef1e7e7794a2c244e3d9b5ad130d).
- `ClickHouse/tokenomics-viewer` @ [`119f4a4`](https://github.com/ClickHouse/tokenomics-viewer/tree/119f4a432c396bd5fd3885a22f5a631c1e6da73c).
- Aider @ [`5dc9490`](https://github.com/Aider-AI/aider/tree/5dc9490bb35f9729ef2c95d00a19ccd30c26339c), Cline @ [`9989d14`](https://github.com/cline/cline/tree/9989d14323e87ca176c90916100e9437751b9129) and Gemini CLI @ [`34a994f`](https://github.com/google-gemini/gemini-cli/tree/34a994f4e4b4017ff3682df2a6da949073b3cbea).
- GenAI semconv @ [`e07e65d`](https://github.com/open-telemetry/semantic-conventions-genai/tree/e07e65d27b66c4b4f65371b8e414961dad8e92f6), cli-guidelines @ [`697d6a2`](https://github.com/cli-guidelines/cli-guidelines/blob/697d6a29fc8c93d3981a755c0c7683507ad39c3e/content/_index.md) and the GOV.UK Design System @ [`0b37362`](https://github.com/alphagov/govuk-design-system/blob/0b37362dfa172a7b010b364c9f2c1ff613f989ba/src/components/table/index.md).
- Provider docs, fetched as Markdown on 2026-12-17 (unversioned pages):
  - Anthropic: [prompt caching](https://platform.claude.com/docs/en/build-with-claude/prompt-caching), [pricing](https://platform.claude.com/docs/en/about-claude/pricing), [context windows](https://platform.claude.com/docs/en/build-with-claude/context-windows), [tool search](https://platform.claude.com/docs/en/agents-and-tools/tool-use/tool-search-tool), [tool use with prompt caching](https://platform.claude.com/docs/en/agents-and-tools/tool-use/tool-use-with-prompt-caching), [context editing](https://platform.claude.com/docs/en/build-with-claude/context-editing).
  - OpenAI: [prompt caching](https://developers.openai.com/api/docs/guides/prompt-caching), [pricing](https://developers.openai.com/api/docs/pricing).
- Long-context research, read from the authors' repos:
  - NoLiMa @ [`cb14780`](https://github.com/adobe-research/NoLiMa/tree/cb14780b249fecf2851127b2101a062c1b2c6430)
  - RULER @ [`db43f92`](https://github.com/NVIDIA/RULER/tree/db43f92ff634bbce1c33d1fb15858aec4bba509a)
  - Chroma context-rot @ [`af80a08`](https://github.com/chroma-core/context-rot/tree/af80a08018f2b7257c0336d04bcd02f936088106)
  - Lost in the Middle ([arXiv 2307.03172](https://arxiv.org/abs/2307.03172), repo @ [`29b8a6d`](https://github.com/nelson-liu/lost-in-the-middle/tree/29b8a6d042ce29abccee3db1a73171a107d7e6af))

These pages returned 403 to the fetcher: code.claude.com and docs.claude.com (Claude Code docs), anthropic.com/engineering, arxiv.org, ccusage.com, clig.dev and aider.chat. Claude Code facts below therefore rest on its official CHANGELOG. Anything taken from search snippets or third-party blogs is marked [secondary].

All worked examples are synthetic. The five requests in §2.3 supply the numbers for both report layouts in §3.1. They illustrate the arithmetic, not typical usage. "Cost" means API-equivalent cost (omp's `usage.cost`), not a bill.

> **Corrections to earlier notes**
> - [2026-12-07-prior-art-agent-sessions.md](2026-12-07-prior-art-agent-sessions.md) §2.4 says Codex has "no cache-write field: OpenAI does not bill a cache write". That is no longer true. Codex `TokenUsage` now has `cache_write_input_tokens` ([protocol.rs L2653-L2672](https://github.com/openai/codex/blob/16dc7ef1e1e334790a685683969d64c4190d66e7/codex-rs/protocol/src/protocol.rs#L2653-L2672)). OpenAI bills cache writes at 1.25× input for GPT-5.6 and later ([prompt caching](https://developers.openai.com/api/docs/guides/prompt-caching), "GPT-5.6 and later").
> - Same note, §2.2 and the field table: "compaction threshold: yes (`session_init`)" overstates what the format guarantees. `session_init` is the subagent revival entry, and `compactionThreshold` on it is optional ([docs/session.md L507-L530](https://github.com/can1357/oh-my-pi/blob/7f7ede0c9f2e295c188d8b1979db120bf61d3109/docs/session.md#L507-L530)). A main session's threshold has to come from configuration.
> - Same note, §3: "ccusage lists `pi-agent`; omp support is unverified". ccusage now documents reading omp as a named `pi` store pointed at `~/.omp/agent/sessions` ([pi/index.md L35-L50](https://github.com/ryoppippi/ccusage/blob/7c35dbcba051ef1e7e7794a2c244e3d9b5ad130d/docs/guide/pi/index.md#L35-L50)).

## 1. TL;DR
- **Every harness view shows the current context against the model's window.** The unit is tokens plus "% of window", "% left" or "% used". None of them shows where context went over many requests, split by part. omp stats comes closest, with a per-session context curve and a "compounding" cost model for tool output it removed. Other post-hoc tools split the prompt within one session; see the [analytics survey](2026-12-17-context-in-session-analytics-tools.md) §2.3–§2.5. Window percentages suit a live session, not a historical report.
- **The best views put an action next to each row.**
  - Aider: `/drop`, `/clear`, `--map-tokens`.
  - Claude Code `/context`: "context-heavy tools, memory bloat, capacity warnings with specific optimization tips".
  - Cline: click the bar to set the auto-condense threshold.
  - Gemini CLI: warning colour at the compression threshold.
- **The `contextSnapshot` mixes two kinds of number.** `promptTokens` is provider-reported. `nonMessageTokens` and `toolSchemaTokens` are tokenizer estimates made at send time ([types.ts L1691-L1713](https://github.com/can1357/oh-my-pi/blob/7f7ede0c9f2e295c188d8b1979db120bf61d3109/packages/ai/src/types.ts#L1691-L1713)). Conversation, computed as `promptTokens - nonMessageTokens`, inherits the estimate's error. It can be negative (§2.3).
- **Coverage matters.** omp writes a snapshot only when `stopReason` is neither `aborted` nor `error` ([agent-session.ts L5706-L5712](https://github.com/can1357/oh-my-pi/blob/7f7ede0c9f2e295c188d8b1979db120bf61d3109/packages/coding-agent/src/session/agent-session.ts#L5706-L5712)). Helper calls (`model_usage`) have no snapshot but can still incur cost. Report them separately.
- **How you aggregate changes the answer.** In the synthetic example, tool schemas are 4.07% of total prompt tokens, 9.83% by mean of per-request shares and 16.54% by mean of per-session shares. Each number answers a different question (§2.7).
- **Token shares are not cost shares.** A cache write can cost more than an uncached input token and a read much less. Pricing fixed overhead requires assumptions about which parts of the prompt are cached (§2.4).
- **Long contexts matter beyond cost.**
  - Volume: report both the share of requests above a size band and the share of prompt tokens they account for.
  - Quality: Anthropic's docs say accuracy and recall degrade as context grows ("context rot"). NoLiMa and RULER measure "effective lengths" far below the claimed windows.
  - Price steps depend on the model. There is none on Claude 4.6+ (except Haiku 5.5 above 100k), and OpenAI input price doubles above 272k. So 100k and 200k are size bands, not price lines.
- **Recommendation (§3):** show, in order:
  1. a coverage line;
  2. parts as tokens and share of totals;
  3. fixed overhead per request (median and p90);
  4. context size distribution with the >100k and >200k bands;
  5. compactions.

  Per-session growth, per-project overhead, per-model bands and cost attribution need separate analyses (§3.2).

## 2. Findings

### 2.1 Prior art: how tools present context

| Tool / view | Unit | Scope | Parts shown | Action it points to | Source |
|---|---|---|---|---|---|
| Claude Code `/context` | tokens and % of window; the legend "names its unit once" | current context of one session | system prompt, system tools, MCP tools (deferred ones grouped one row per server), MCP server instructions, memory files, skills, agents, slash commands, messages, free space, autocompact buffer; top 10 rows per list | "actionable suggestions … context-heavy tools, memory bloat, and capacity warnings with specific optimization tips"; `/context all` gives per-item estimates | CHANGELOG [L1889](https://github.com/anthropics/claude-code/blob/ffdfe9fa9d4611a6faddfbbfc16d3bdfaac3bf4c/CHANGELOG.md#L1889) (2.1.332), [L3735](https://github.com/anthropics/claude-code/blob/ffdfe9fa9d4611a6faddfbbfc16d3bdfaac3bf4c/CHANGELOG.md#L3735) (2.1.319), [L6147](https://github.com/anthropics/claude-code/blob/ffdfe9fa9d4611a6faddfbbfc16d3bdfaac3bf4c/CHANGELOG.md#L6147) (2.1.283), [L10114](https://github.com/anthropics/claude-code/blob/ffdfe9fa9d4611a6faddfbbfc16d3bdfaac3bf4c/CHANGELOG.md#L10114) (2.1.139), [L10854](https://github.com/anthropics/claude-code/blob/ffdfe9fa9d4611a6faddfbbfc16d3bdfaac3bf4c/CHANGELOG.md#L10854) (2.1.101), [L11523](https://github.com/anthropics/claude-code/blob/ffdfe9fa9d4611a6faddfbbfc16d3bdfaac3bf4c/CHANGELOG.md#L11523) (2.1.74), [L12590](https://github.com/anthropics/claude-code/blob/ffdfe9fa9d4611a6faddfbbfc16d3bdfaac3bf4c/CHANGELOG.md#L12590) (2.0.74); row labels and the grid glyphs [secondary: third-party captures found by search] |
| Claude Code status line `context_window` | `used_percentage` / `remaining_percentage` against the **auto-compact window**; `total_input_tokens / context_window_size` for the full window | current context | none | none | CHANGELOG [L987](https://github.com/anthropics/claude-code/blob/ffdfe9fa9d4611a6faddfbbfc16d3bdfaac3bf4c/CHANGELOG.md#L987) (2.1.336), [L10259](https://github.com/anthropics/claude-code/blob/ffdfe9fa9d4611a6faddfbbfc16d3bdfaac3bf4c/CHANGELOG.md#L10259) |
| omp `/context` | tokens and % of window, one decimal; `<0.1%` for tiny parts | current context | Overview: system prompt, instruction files, skills, built-in tools, custom tools, user/developer messages, assistant messages, thinking, tool calls, tool output (with per-tool children sorted by tokens), Auto-Compact Buffer, Free Space; each opens to its entries | "N left before auto-compaction at X%", "Past auto-compaction"; snapcompact savings estimate | [context-view-model.ts L13-L24](https://github.com/can1357/oh-my-pi/blob/7f7ede0c9f2e295c188d8b1979db120bf61d3109/packages/coding-agent/src/session/context-view-model.ts#L13-L24), [context-viewer.tsx L266-L304, L360-L371](https://github.com/can1357/oh-my-pi/blob/7f7ede0c9f2e295c188d8b1979db120bf61d3109/packages/coding-agent/src/ui/overlays/panels/context-viewer.tsx#L266-L304), [context-report.ts L10-L33](https://github.com/can1357/oh-my-pi/blob/7f7ede0c9f2e295c188d8b1979db120bf61d3109/packages/coding-agent/src/slash-commands/helpers/context-report.ts#L10-L33) |
| omp `omp stats --summary` | tokens, "Cache Rate", "Cache Savings", API-equivalent USD (unpriced requests flagged) | aggregated: all, by model, by folder | none | none | [stats/src/index.ts L68-L107](https://github.com/can1357/oh-my-pi/blob/7f7ede0c9f2e295c188d8b1979db120bf61d3109/packages/stats/src/index.ts#L68-L107), [README L13-L21](https://github.com/can1357/oh-my-pi/blob/7f7ede0c9f2e295c188d8b1979db120bf61d3109/packages/stats/README.md#L13-L21) |
| omp stats Spotlight (experiment view) | tokens and USD; ratios with bootstrap 90% intervals over sessions; main/subagent/all scope | per request (session context chart) and aggregated | tool-output share of context; per-request `contextTokens` with a `compacted` flag | measures one change (tool-output shaping): gross saving, clawback, "compounding" (saved tokens × later requests until a compaction, priced at each later request's cache-read rate plus one write), net USD | [shared-types.ts L375-L380, L452-L484, L762, L813-L831](https://github.com/can1357/oh-my-pi/blob/7f7ede0c9f2e295c188d8b1979db120bf61d3109/packages/stats/src/shared-types.ts#L452-L484) |
| Codex footer and `/status` | "N% context left", "N% left (used / window)" | last request | none; 12,000 tokens of "prompts, tools and space to call compact" subtracted from both used and window so a new session shows 100% | none in the indicator | [protocol.rs L2843-L2890](https://github.com/openai/codex/blob/16dc7ef1e1e334790a685683969d64c4190d66e7/codex-rs/protocol/src/protocol.rs#L2843-L2890), [footer.rs L950-L967](https://github.com/openai/codex/blob/16dc7ef1e1e334790a685683969d64c4190d66e7/codex-rs/tui/src/bottom_pane/footer.rs#L950-L967), [status/card.rs L405-L420](https://github.com/openai/codex/blob/16dc7ef1e1e334790a685683969d64c4190d66e7/codex-rs/tui/src/status/card.rs#L405-L420) |
| Gemini CLI footer | "N% used" = last prompt tokens ÷ model limit | last request | none | warning colour at the configured `compressionThreshold`, error at 100% | [contextUsage.ts L9-L30](https://github.com/google-gemini/gemini-cli/blob/34a994f4e4b4017ff3682df2a6da949073b3cbea/packages/cli/src/ui/utils/contextUsage.ts#L9-L30), [ContextUsageDisplay.tsx L28-L50](https://github.com/google-gemini/gemini-cli/blob/34a994f4e4b4017ff3682df2a6da949073b3cbea/packages/cli/src/ui/components/ContextUsageDisplay.tsx#L28-L50) |
| Cline task header | % of window, used / remaining tokens; input, output, cache writes, cache reads | current task | none | "Auto Condense Threshold … Click on the context window bar to set a new threshold" | [ContextWindowSummary.tsx L121-L160](https://github.com/cline/cline/blob/9989d14323e87ca176c90916100e9437751b9129/apps/vscode/webview-ui/src/components/chat/task-header/ContextWindowSummary.tsx#L121-L160) |
| Aider `/tokens` | tokens and USD at the **uncached** input price per row; remaining window | current context | system messages, chat history, repository map, each file | a tip on every row: "use /clear to clear", "use --map-tokens to resize", "/drop to remove"; "/drop or /clear to make space" near the limit | [commands.py L445-L551](https://github.com/Aider-AI/aider/blob/5dc9490bb35f9729ef2c95d00a19ccd30c26339c/aider/commands.py#L445-L551) |
| ccusage reports | tokens by type (input, output, cache create, cache read, total) and USD | aggregated by day, week, month, session, 5-hour block; `└─` per-model rows | none | none; JSON marks `unpricedModels` / `missingPricing` so "free" differs from "unknown" | [daily-reports.md L110-L131](https://github.com/ryoppippi/ccusage/blob/7c35dbcba051ef1e7e7794a2c244e3d9b5ad130d/docs/guide/daily-reports.md#L110-L131), [json-output.md L33-L76](https://github.com/ryoppippi/ccusage/blob/7c35dbcba051ef1e7e7794a2c244e3d9b5ad130d/docs/guide/json-output.md#L33-L76) |
| ccusage statusline | input tokens and % of context limit, green below 50% and yellow below 80% (configurable) | current session | none | colour only | [statusline.md L179-L185, L263-L268](https://github.com/ryoppippi/ccusage/blob/7c35dbcba051ef1e7e7794a2c244e3d9b5ad130d/docs/guide/statusline.md#L179-L185) |
| tokenomics-viewer | USD, tokens, shares; per-event averages; cache-read share, reasoning share | aggregated by project, model, effort | none: context snapshots are explicitly not turned into usage | deterministic recommendations, each with `id`, `title`, `confidence`, `evidence` (with sample size) and `caveat`; it refuses to rank effort without outcome data | [README L395-L403, L465-L471](https://github.com/ClickHouse/tokenomics-viewer/blob/119f4a432c396bd5fd3885a22f5a631c1e6da73c/README.md#L395-L403), [recommendations.js L33-L43](https://github.com/ClickHouse/tokenomics-viewer/blob/119f4a432c396bd5fd3885a22f5a631c1e6da73c/lib/recommendations.js#L33-L43) |

What follows from the table:
- **Two families of view.** Live views (Claude Code, omp `/context`, Codex, Gemini, Cline, Aider) show one session's current context against its window. Post-hoc views (ccusage, tokenomics-viewer, `omp stats`) show tokens and cost by type over time, but no parts. No tool in the table aggregates the part split over many requests. That gap is Lucius's niche.
- **Percent of window is the live unit, and it is defined differently everywhere.**
  - Claude Code's status line counts against the auto-compact window, not the full window.
  - Codex subtracts a fixed 12k baseline.
  - omp and Gemini divide by the model's full window.
  - In a historical report that mixes models with 200k, 400k and 1M windows, "% of window" has no single meaning [INFERENCE].
- **Estimates scaled to a provider total.** omp's viewer weights categories by tokenizer estimates, then allocates the provider-anchored total across them by largest remainder ([context-viewer.tsx L232-L264](https://github.com/can1357/oh-my-pi/blob/7f7ede0c9f2e295c188d8b1979db120bf61d3109/packages/coding-agent/src/ui/overlays/panels/context-viewer.tsx#L232-L264)). Claude Code falls back to "a local estimate when the token-counting API is unavailable" ([L7440](https://github.com/anthropics/claude-code/blob/ffdfe9fa9d4611a6faddfbbfc16d3bdfaac3bf4c/CHANGELOG.md#L7440), 2.1.261) and has fixed estimate errors repeatedly ([L3525](https://github.com/anthropics/claude-code/blob/ffdfe9fa9d4611a6faddfbbfc16d3bdfaac3bf4c/CHANGELOG.md#L3525), [L6369](https://github.com/anthropics/claude-code/blob/ffdfe9fa9d4611a6faddfbbfc16d3bdfaac3bf4c/CHANGELOG.md#L6369), [L10854](https://github.com/anthropics/claude-code/blob/ffdfe9fa9d4611a6faddfbbfc16d3bdfaac3bf4c/CHANGELOG.md#L10854)). Part numbers are estimates in every tool.
- **Agent-readable output is designed for.** Claude Code stopped putting its grid into the conversation: "Claude now reads only the table" ([L3656](https://github.com/anthropics/claude-code/blob/ffdfe9fa9d4611a6faddfbbfc16d3bdfaac3bf4c/CHANGELOG.md#L3656); the earlier version wasted "~1.6k tokens per call", [L10291](https://github.com/anthropics/claude-code/blob/ffdfe9fa9d4611a6faddfbbfc16d3bdfaac3bf4c/CHANGELOG.md#L10291)). That table keeps "its 10 largest rows" ([L3735](https://github.com/anthropics/claude-code/blob/ffdfe9fa9d4611a6faddfbbfc16d3bdfaac3bf4c/CHANGELOG.md#L3735)).

### 2.2 What omp's `contextSnapshot` measures

| Field | Kind | Source |
|---|---|---|
| `promptTokens` | normally provider-reported: `usage.contextTokens` if present, else `input + cacheRead + cacheWrite` (exceptions below) | [types.ts L1692](https://github.com/can1357/oh-my-pi/blob/7f7ede0c9f2e295c188d8b1979db120bf61d3109/packages/ai/src/types.ts#L1691-L1713), [compaction.ts L316-L325](https://github.com/can1357/oh-my-pi/blob/7f7ede0c9f2e295c188d8b1979db120bf61d3109/packages/agent/src/compaction/compaction.ts#L316-L325) |
| `nonMessageTokens` | estimate at send time: tokenizer count of the system prompt blocks plus the tool schemas | [context-usage.ts L455-L472](https://github.com/can1357/oh-my-pi/blob/7f7ede0c9f2e295c188d8b1979db120bf61d3109/packages/coding-agent/src/session/context-usage.ts#L455-L472) |
| `toolSchemaTokens` | estimate, inside `nonMessageTokens`; **0 when the model defers schemas server-side** (`toolSchemasInContext === false`); absent on snapshots older than the field | [context-usage.ts L361-L368](https://github.com/can1357/oh-my-pi/blob/7f7ede0c9f2e295c188d8b1979db120bf61d3109/packages/coding-agent/src/session/context-usage.ts#L361-L368), [session-stats.ts L28-L33](https://github.com/can1357/oh-my-pi/blob/7f7ede0c9f2e295c188d8b1979db120bf61d3109/packages/coding-agent/src/session/session-stats.ts#L28-L33) |
| `compactionEpoch` | per-process counter of history rewrites, including compactions | [types.ts L1700-L1711](https://github.com/can1357/oh-my-pi/blob/7f7ede0c9f2e295c188d8b1979db120bf61d3109/packages/ai/src/types.ts#L1691-L1713) |
| `historyRewriteTokensRemoved` | optional; tokens removed by local history rewrites after the snapshot | same |

Interpretation:
- **Prompt totals.** If the normal sum is zero, omp can fall back to `totalTokens − orchestration`, which includes output. A provider override can itself be estimated. `tokensMissing` means unknown, not zero. See the [harness note](2026-12-17-context-data-by-harness.md) §2.1 for the exceptions and the scope of `compactionEpoch`.
- **Deferred schemas.** A zero tool-schema part need not mean tools are absent. Definitions can still reach the model on demand as `tool_reference` blocks in the conversation ([tool use with prompt caching](https://platform.claude.com/docs/en/agents-and-tools/tool-use/tool-use-with-prompt-caching), "Deferred tools are not included in the system-prompt prefix").
- **Negative conversation part.** Compare `promptTokens` with `nonMessageTokens`. The difference is a residual, not a direct count of messages. Compare first-request residuals by model and tokenizer to check for systematic discrepancies.
- **Coverage.** Count requests without a snapshot by `stopReason`. Count `model_usage` helper calls and their prompt tokens separately; neither group enters the part shares.
- **Cache TTL.** Compare `usage.cttl.ephemeral1h` with `cacheWrite` before applying the 1-hour rate to Anthropic writes.

### 2.3 Worked example (entirely synthetic)

Each row is one invented assistant request with a snapshot. All numbers are tokens. Other non-message = non-message − tool schemas; conversation = prompt − non-message.

| Session | Request | Prompt | Non-message | Tool schemas | Other non-message | Conversation |
|---|---:|---:|---:|---:|---:|---:|
| A | 1 | 40,000 | 12,000 | 4,000 | 8,000 | 28,000 |
| A | 2 | 160,000 | 12,000 | 4,000 | 8,000 | 148,000 |
| A | 3 | 240,000 | 12,000 | 4,000 | 8,000 | 228,000 |
| A | 4 | 80,000 | 12,000 | 4,000 | 8,000 | 68,000 |
| B | 1 | 20,000 | 22,000 | 6,000 | 16,000 | −2,000 |
| **Total** | | **540,000** | **70,000** | **22,000** | **48,000** | **470,000** |

Session B deliberately illustrates an estimate larger than the prompt. Clamping its residual to zero would make the parts sum to 542,000 rather than 540,000.

For the coverage example, add two assistant requests without snapshots (one aborted, one error) and two helper calls with 5,000 and 7,000 prompt tokens. None enters the table. Assume a single explicit compaction between A3 and A4: A3 has 1,000 output tokens, so `tokensBefore` is 241,000; set the `tokensAfter` estimate to 60,000. The adjacent prompt totals, 240,000 and 80,000, measure something different.

| Measure | Synthetic result |
|---|---|
| Tool schemas / other non-message / conversation by ratio of totals | 4.07% / 8.89% / 87.04% |
| Mean of per-request shares | 9.83% / 23.67% / 66.50% |
| Mean of per-session shares | 16.54% / 43.08% / 40.38% |
| Prompt tokens per request | median 80,000; p90 and max 240,000 |
| Requests > 100k | 2 of 5 (40%); 400,000 of 540,000 prompt tokens (74.07%) |
| Requests > 200k | 1 of 5 (20%); 240,000 of 540,000 prompt tokens (44.44%) |
| Concentration | Session A accounts for 520,000 of 540,000 prompt tokens (96.30%) |

Percentiles here use nearest rank: sort ascending and take position `ceil(p × count)` starting at 1. The size bands overlap; do not add them.

### 2.4 Cache pricing turns fixed overhead into a per-request multiplier

- **Anthropic multipliers.** A 5-minute cache write costs 1.25× base input, a 1-hour write 2×, and a read 0.1× on most models (0.05× on Opus/Sonnet 5.5, 0.025× on Fable/Mythos 5.1+) ([pricing, Prompt caching](https://platform.claude.com/docs/en/about-claude/pricing)). Caching "saves money after a small number of cache reads": one read for 5-minute writes, two for 1-hour writes (same page).
- **OpenAI multipliers.** GPT-5.6+ writes cost 1.25× for the default 30-minute lifetime and 2.5× for 12 hours. Reads cost 0.1×, or 0.05× on some GPT-6.x models. Earlier models charge no cache write. The page's own example: "one write and nine full reads cost 2.15× … compared with 10× without caching" ([prompt caching](https://developers.openai.com/api/docs/guides/prompt-caching)).
- **The prefix order decides what changes break the cache.** The cache follows `tools → system → messages`. "Modifying tool definitions" invalidates the entire cache ([tool use with prompt caching](https://platform.claude.com/docs/en/agents-and-tools/tool-use/tool-use-with-prompt-caching), "What invalidates your cache"). Claude Code fixed exactly this cost: "mid-session MCP and plugin tools being added to the tool list … broke prompt-cache reuse", and it now keeps "the tool list byte-stable" ([L7306](https://github.com/anthropics/claude-code/blob/ffdfe9fa9d4611a6faddfbbfc16d3bdfaac3bf4c/CHANGELOG.md#L7306), [L7241](https://github.com/anthropics/claude-code/blob/ffdfe9fa9d4611a6faddfbbfc16d3bdfaac3bf4c/CHANGELOG.md#L7241)). Clearing tool results "invalidates cached prompt prefixes", which is why `clear_at_least` exists ([context editing](https://platform.claude.com/docs/en/build-with-claude/context-editing)).
- **Cost of a fixed block** [INFERENCE, from the multipliers above]. Take `X` tokens that sit in the prefix for a whole session of `n` requests, assume the cache never expires or breaks, and let `p` be the base input price:

  $$\text{cost} \approx X \cdot p \cdot \big(w + (n-1)\,r\big)$$

  **Independent synthetic pricing example.** Assume five requests, one 1-hour write and four reads (`w = 2`, `r = 0.1`). That is `2.4·X·p`, compared with `5·X·p` uncached. A 10,000-token block at $5/MTok costs $0.12 instead of $0.25. The write accounts for 20% of the block's token volume but $0.10 of its $0.12 cost.
- **Attribution model, not a provider measurement.** Assign each request's cache reads to the prefix first (tools, then system, then messages), then allocate writes and uncached input. Price each component at its own rate. Check how often a non-first request writes more than half its prompt to cache; investigate expiry or invalidation rather than assuming either was the cause.
- **Conversation growth.** New conversation tokens may be written once, then read on later requests. With initial conversation size zero, constant growth `g` per request and no compaction, `Σ conversation = g·n·(n−1)/2`, while fixed overhead grows linearly as `n·F`. Conversation outweighs fixed overhead once `n > 2F/g + 1`. In a synthetic session with `F = 12k` and `g = 4k`, that happens on request 8. This is why long sessions can dominate the ratio of totals.

### 2.5 Why long contexts matter beyond cost

- **Quality.** "More context isn't automatically better. As token count grows, accuracy and recall degrade, a phenomenon known as *context rot*" ([Anthropic, context windows](https://platform.claude.com/docs/en/build-with-claude/context-windows)). Anthropic's context-engineering post frames this as a finite "attention budget" and recommends "the smallest possible set of high-signal tokens", with subagents returning condensed summaries [secondary: search snippets; anthropic.com returned 403].
- **Measured degradation.**
  - NoLiMa defines "effective length" as the longest context keeping 85% of the short-context score. GPT-4.1 claims 1M but is effective to 16K; GPT-4o claims 128K, effective 8K; Claude 3.5 Sonnet claims 200K, effective 4K ([NoLiMa README L9-L35](https://github.com/adobe-research/NoLiMa/blob/cb14780b249fecf2851127b2101a062c1b2c6430/README.md#L9-L35)).
  - RULER: "almost all models fall below the threshold before reaching the claimed context lengths" ([RULER README L53-L55](https://github.com/NVIDIA/RULER/blob/db43f92ff634bbce1c33d1fb15858aec4bba509a/README.md#L53-L55)).
  - Chroma finds "model performance varies significantly as input length changes, even on simple tasks" ([context-rot README](https://github.com/chroma-core/context-rot/blob/af80a08018f2b7257c0336d04bcd02f936088106/README.md)).
  - Lost in the Middle finds performance highest when relevant information is at the start or end of the context ([arXiv 2307.03172](https://arxiv.org/abs/2307.03172); abstract via [secondary] snippet).
  - Caveat: these benchmarks cover specific models and tasks. They show the direction, not universal thresholds.
- **Tool count.** "Claude's ability to pick the right tool degrades once you exceed 30–50 available tools". A five-server MCP setup "can consume ~55k tokens in definitions", and tool search "typically reduces this by over 85 percent" ([tool search](https://platform.claude.com/docs/en/agents-and-tools/tool-use/tool-search-tool), "Context bloat"). Deferred tools keep the prefix cache intact (§2.2).
- **Price steps are per model, not universal.**
  - Claude 4.6+ bills "a 900k-token request … at the same per-token rate as a 9k-token request".
  - Haiku 5.5 charges 5× more above 100,000 prompt tokens, counting cache reads and writes in the length ([pricing, Long context pricing](https://platform.claude.com/docs/en/about-claude/pricing)).
  - OpenAI flagship models switch to "Long" rates above 272,000 input tokens, about 2× input ([pricing](https://developers.openai.com/api/docs/pricing)).
  - So the proposed 100k and 200k bands mark size, not price or a universal quality threshold. The price lines differ by model.

### 2.6 Levers and the metric that shows each one's effect

| Lever | Metric that moves | Why this metric | Available from `contextSnapshot` alone? |
|---|---|---|---|
| Drop or defer tools / MCP servers | tool-schema tokens per request (median, p90), × requests; tool-schema share of prompt tokens | Schemas are a fixed block on every request (§2.4). The per-request median shows the size of the lever; × requests and the cache-read price show its cost. Share of totals can hide it behind conversation growth (§2.7) | Yes. Pair with Tool call counts per tool to find tools that are never called. A drop to 0 can mean deferral, not removal (§2.2) |
| Trim rules / AGENTS.md / skills list / system prompt | other non-message tokens per request; first-request prompt (start-up cost) | Same fixed-block logic. Start-up cost is paid again by every subagent spawn | Only as one lump; identifying the file needs per-file estimates. AGENTS.md differs per project, so group by Project |
| System prompt changes (harness version, model role) | other non-message tokens per request before vs after a date | An Experiment needs a stable metric with a spread; the median and p90 per request are robust to session length [INFERENCE] | Yes, as a lump |
| Compaction threshold | prompt-size distribution (median, p90, max); requests above bands; compaction count with tokens before/after; requests per compaction epoch | The threshold caps peak size. Its effect shows in p90 and max, not the median, and in how much each compaction frees | Partly: a main session's threshold is not in the snapshot (Corrections); it needs configuration data |
| Subagent delegation | per session kind: prompt tokens, start-up cost per spawn, peak and growth per session; main-session growth per request | Delegation incurs a fresh start-up cost and may slow growth in the main session. Compare growth and cost for both kinds of session | Kind needs session metadata. The counterfactual needs an Experiment, not a snapshot |
| Model choice | per model: prompt-size distribution, requests above that model's price step, cache-read multiplier, window | Price steps and cache multipliers differ per model (§2.4, §2.5). Tokenizers differ, so compare parts within a model [INFERENCE] | Yes, with a price table for the steps |
| Session length / when to start fresh | conversation growth per request; Σ prompt per session vs requests | Check how mean context size varies with session length against the growth model (§2.4) | Yes, per session |

### 2.7 Ratio of totals vs average of ratios

- The three aggregations in the synthetic example (§2.3) answer different questions:
  - **Ratio of totals** (Σpart ÷ Σprompt): "Of all prompt tokens processed, how many were this part?" Every token counts equally. For tool schemas, `22,000 / 540,000 = 4.07%`. To combine groups, sum their numerators and denominators separately before dividing.
  - **Mean of per-request ratios**: "What share does this part take on an average request?" Every request counts equally. The five tool-schema shares average 9.83%.
  - **Mean of per-session ratios**: every session counts equally. For tool schemas, average `16,000 / 520,000` and `6,000 / 20,000` to get 16.54%.
- Showing only the ratio of totals can obscure the fixed overhead (12,000 tokens on the median request in this example). Showing absolute per-request medians next to the shares fixes this without averaging ratios. That is the same move Aider and Claude Code make by listing tokens beside percentages.

### 2.8 Pitfalls

- **Cached tokens can dominate raw counts.** Show cost by cache state, or at least the cache split, before anyone acts on a token share.
- **"Cache rate" means three things.**
  - Lucius: `cacheRead ÷ (input + cacheRead + cacheWrite)` ([usage/report.go](../../domain/usage/report.go)).
  - `omp stats`: `cache_read ÷ (input + cache_read)`, which leaves writes out of the denominator ([README L17](https://github.com/can1357/oh-my-pi/blob/7f7ede0c9f2e295c188d8b1979db120bf61d3109/packages/stats/README.md#L13-L21)).
  - Codex's headline "total" is non-cached input plus output ([protocol.rs L2860](https://github.com/openai/codex/blob/16dc7ef1e1e334790a685683969d64c4190d66e7/codex-rs/protocol/src/protocol.rs#L2843-L2890)).
  - Name the denominator wherever a rate appears, especially when cross-checking against those tools.
- **Estimated vs provider-reported.** Only `promptTokens` is provider-reported. Tool schemas and other non-message are estimates, and conversation is a difference of the two kinds. Label the parts as estimated. Clamping negative conversation to 0 would break "parts add up to prompt tokens", so count the negatives instead of hiding them.
- **Negative or missing parts.**
  - Negative conversation parts: the non-message estimate can exceed the prompt total (§2.3).
  - Missing `toolSchemaTokens`: possible on older omp versions (the field is optional).
  - A 0 tool-schema part: possible with deferral.
  - Each needs its own count in the output.
- **What the denominator includes.** Requests without a snapshot and helper calls are excluded from the part shares. Both can cost money. The coverage line has to say what was left out.
- **Mixed models.** Tokenizers and windows differ by model, so neither the part split nor "% of window" means the same thing across models [INFERENCE]. A per-model breakdown belongs next to any aggregate that mixes them.
- **Concentration.** A change in the totals can come from one long session (§2.3). Check per-session views before attributing a before/after difference to an Experiment.
- **Live files.** Sessions still being written change the counts between runs. Reports should state their period and when they were generated, as the period section already does.

### 2.9 Text table layout (`--format table`)

Evidence:
- "When comparing columns of numbers, align the numbers to the right" ([GOV.UK table L44-L46](https://github.com/alphagov/govuk-design-system/blob/0b37362dfa172a7b010b364c9f2c1ff613f989ba/src/components/table/index.md#L44-L46)). Aider right-justifies its token column ([commands.py L516-L517](https://github.com/Aider-AI/aider/blob/5dc9490bb35f9729ef2c95d00a19ccd30c26339c/aider/commands.py#L445-L551)), and ccusage right-aligns every number.
- Name the unit once in the legend or header, not on every row (Claude Code [L1889](https://github.com/anthropics/claude-code/blob/ffdfe9fa9d4611a6faddfbbfc16d3bdfaac3bf4c/CHANGELOG.md#L1889)).
- Keep long lists to the largest rows (top 10), and group items that are not loaded (Claude Code [L3735](https://github.com/anthropics/claude-code/blob/ffdfe9fa9d4611a6faddfbbfc16d3bdfaac3bf4c/CHANGELOG.md#L3735)).
- Put sub-rows under their group with `└─` (ccusage daily `--breakdown`).
- Machine-readable output stays available: "Display output as formatted JSON if `--json` is passed". "Disable color if your program is not in a terminal", and honour `NO_COLOR` ([cli-guidelines L538-L559, L633-L645](https://github.com/cli-guidelines/cli-guidelines/blob/697d6a29fc8c93d3981a755c0c7683507ad39c3e/content/_index.md#L538-L559)). Lucius already defaults to JSON.

Opinion, offered as guidance only:
- Order the section so that trust comes before numbers: coverage first, then the parts, then size.
- Show tokens with thousands separators and shares as percent with one decimal. The JSON keeps basis points.
- Medians of parts don't add up to the median total. Put them in a separate "per request" block, not in a "sum" column.

### 2.10 JSON for a later AI step

Evidence for each point:
- **Units in the key.** Lucius already does this (`input_tokens`, `cost_usd`, `cache_hit_rate_bps`; [cli.go L76-L84](../../adapters/cli/cli.go)). OTel uses `{token}` as the unit, and its `input_tokens` includes cached tokens ([semconv registry](https://github.com/open-telemetry/semantic-conventions-genai/blob/e07e65d27b66c4b4f65371b8e414961dad8e92f6/docs/gen-ai/registry/metrics/gen_ai.client.inference.usage.input_tokens.md)).
- **"Unknown" separate from "zero".** ccusage adds `totals.unpricedModels` and `missingPricing` so that "scripts and dashboards can tell 'free' from 'unknown'" ([json-output.md L33-L40](https://github.com/ryoppippi/ccusage/blob/7c35dbcba051ef1e7e7794a2c244e3d9b5ad130d/docs/guide/json-output.md#L33-L40)). For Lucius, the same applies to requests without a snapshot and to negative parts.
- **Evidence travels with the claim.** tokenomics-viewer recommendations carry `evidence` with sample size, `confidence` and `caveat` ([recommendations.js L33-L43](https://github.com/ClickHouse/tokenomics-viewer/blob/119f4a432c396bd5fd3885a22f5a631c1e6da73c/lib/recommendations.js#L33-L43)). A Finding should include its evidence, confidence and the question it answers.
- **Distributions, not just sums.** OTel's per-operation token metrics are histograms (`gen_ai.client.inference.operation.input_tokens`, [registry](https://github.com/open-telemetry/semantic-conventions-genai/blob/e07e65d27b66c4b4f65371b8e414961dad8e92f6/docs/gen-ai/registry/metrics/gen_ai.client.inference.operation.input_tokens.md)).

## 3. Recommendations for a context report (opinion, each tied to a decision)

### 3.1 Show first, in this order

| # | Number | Decision it supports |
|---|---|---|
| R1 | **Coverage line:** requests with a snapshot; requests without one, by `stopReason`; helper calls left out (count and prompt tokens); requests with a negative conversation part | Whether to trust the shares. The aborted/error count also points at reliability problems, and the helper count says how much spend the section does not cover |
| R2 | **Parts:** tokens and share of prompt tokens from totals (bps in JSON), with the parts marked estimated | Which part to attack first; conversation vs fixed overhead |
| R3 | **Fixed overhead per request:** median and p90 of tool-schema and other non-message tokens, beside the request count | Whether trimming tools or rules is worth it (§2.4 formula); the before/after metric for a tool or rules Experiment. This is the number the shares hide (§2.7) |
| R4 | **Size:** median, p90 and max prompt tokens per request; requests above 100k and above 200k with their count and share of prompt tokens | Compaction threshold, session length and delegation. Label the bands "size", not "price" (§2.5) |
| R5 | **Compactions:** count explicit entries, distinguish recorded before/after values from adjacent prompts, and count requests following an explicit compaction | Whether compaction fires at all, and how much each one frees: the input for changing the threshold |

Illustrative `--format table` layout using the synthetic example in §2.3:

```text
CONTEXT  synthetic example · prompt tokens by part · assistant requests with a context snapshot
  Requests   5 with snapshot · 2 without (1 aborted, 1 error) · 2 helper calls (12,000 prompt tokens) not counted
  Estimated  tool schemas and other non-message are tokenizer estimates; 1 request has negative conversation

  Part                    Tokens   Share
  Tool schemas            22,000    4.1%
  Other non-message       48,000    8.9%
  Conversation           470,000   87.0%
  All                    540,000  100.0%

  Per request               Median       p90
  Tool schemas               4,000     6,000
  Other non-message          8,000    16,000
  Prompt                    80,000   240,000   max 240,000

  Size band       Requests   Of requests   Of prompt tokens
  > 100,000              2         40.0%              74.1%
  > 200,000              1         20.0%              44.4%

  Compactions  1 · 241,000 tokens before (includes output) · 60,000 after (estimated)
               1 subsequent request with snapshot · adjacent prompts: 240,000 before, 80,000 after
```

Illustrative JSON for the same synthetic example (key names follow the `_tokens` / `_bps` convention):

```json
{
  "context": {
    "requests": {
      "with_snapshot": 5,
      "without_snapshot": 2,
      "without_snapshot_by_stop_reason": { "aborted": 1, "error": 1 },
      "negative_conversation": 1,
      "helper_calls_not_counted": 2,
      "helper_call_prompt_tokens_not_counted": 12000
    },
    "prompt_tokens": 540000,
    "parts": [
      { "part": "tool_schemas", "tokens": 22000, "share_bps": 407, "estimated": true },
      { "part": "other_non_message", "tokens": 48000, "share_bps": 889, "estimated": true },
      { "part": "conversation", "tokens": 470000, "share_bps": 8704, "estimated": true }
    ],
    "per_request_tokens": {
      "prompt": { "median": 80000, "p90": 240000, "max": 240000 },
      "tool_schemas": { "median": 4000, "p90": 6000 },
      "other_non_message": { "median": 8000, "p90": 16000 }
    },
    "size_bands": [
      { "above_prompt_tokens": 100000, "requests": 2, "prompt_tokens": 400000, "prompt_tokens_share_bps": 7407 },
      { "above_prompt_tokens": 200000, "requests": 1, "prompt_tokens": 240000, "prompt_tokens_share_bps": 4444 }
    ],
    "compactions": {
      "count": 1,
      "tokens_before": 241000,
      "tokens_after": 60000,
      "tokens_after_estimated": true,
      "subsequent_requests_with_snapshot": 1,
      "previous_prompt_tokens": 240000,
      "next_prompt_tokens": 80000
    }
  }
}
```

Choices behind the JSON:
- `parts` is a list, so a finer split can add rows without a schema change.
- `estimated` is per part, so a later provider-reported part can say `false`.
- The coverage counts sit next to the numbers they qualify, so an AI step can tell "0" from "not measured".
- Shares are only ever computed from the totals in the same object. A reader can recompute them.

Not recommended for the headline report:
- "% of window" as a headline. Windows differ by model and by harness definition (§2.1).
- Means of ratios (§2.7).
- Costs per part. That needs the prefix-first attribution model from §2.4, which is an [INFERENCE] until it is validated; see §3.2.

### 3.2 Further analyses by session, project and model

| Analysis | Grouping or method | Decision it supports |
|---|---|---|
| Requests, first-request prompt (start-up cost), peak prompt, conversation growth per request, compactions, parts share | Per session | Which sessions to split or compact earlier. Start-up tokens × spawns estimates delegation volume |
| Main vs subagent: parts, start-up cost, growth, peak | By session kind and `session_init.agent` | Whether a subagent kind is worth its start-up cost; which agent definitions carry heavy rules or tools |
| Median other non-message per request; first-request prompt | By project, with per-file estimates where available | Which project's AGENTS.md or rules to trim |
| Size distribution, requests above **that model's** price step (Haiku 5.5: 100k; OpenAI Long: 272k), cache-read multiplier | By model, with a price table | Model choice for long sessions; whether a larger window helps |
| Growth curves: prompt tokens by request index (deciles), with compaction points | By session kind | The compaction threshold, from where curves bend and where p90 sessions end |
| Cost by cache state per part (reads, writes, uncached); possible prefix rewrites (non-first requests writing > 50% of prompt) | `usage.cost` and the prefix-first model | The money value of trimming fixed overhead; detecting cache-breaking changes (tool list churn, TTL expiry) |
| Experiment view: per-request medians of tool-schema and non-message tokens, and p90 prompt | Before vs after an Experiment date, with session counts and a bootstrap interval (omp stats Spotlight pattern) | Whether an applied Recommendation worked |
| Helper calls, next to the context section's "not counted" line | By purpose | Whether to turn off a helper or change how often it runs |

## 4. Open questions
- **How accurate is `nonMessageTokens`?** Compare first-request residuals by model and tokenizer, controlling for user content and tool definitions. Should a report include that calibration check?
- **Thresholds.** Keep fixed 100k/200k bands, or use per-model price steps and a percentage of the effective window? The bands are simple and comparable over time; the price steps tie the bands to money.
- **Main-session compaction threshold.** It is not in the JSONL. Can the Config snapshot (config.yml at collection time) supply it, and how is a mid-period change dated?
- **Deferred tool schemas.** When omp starts deferring schemas, the tool-schema part drops to 0 and the definitions move into conversation as `tool_reference` blocks. Should Lucius flag requests with `toolSchemaTokens == 0` so a before/after comparison isn't misread?
- **Cost per part.** The prefix-first attribution assumes reads cover tools and the system prompt before messages. Anthropic's breakpoint rules ([prompt caching](https://platform.claude.com/docs/en/build-with-claude/prompt-caching), "Cache writes occur only at your breakpoint") make this likely but not certain for omp's breakpoint placement. Check against omp's cache-control placement before showing USD per part.
- **Helper calls.** They have no snapshot. Should the context view report their prompt totals alongside coverage counts, or leave those totals to a separate helper section?
- **Subagent delegation counterfactual.** Can it be measured without a controlled Experiment, for example by matching similar main sessions with and without spawns?
