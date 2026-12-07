# Expected values: `basic`

Work these out by hand from the two JSONL files, not by running Lucius. Tests copy their expected values from here.

Definitions used below:

- **Request:** an assistant `message` (conversation) or a `model_usage` entry (helper call).
- **Prompt tokens:** `input + cacheRead + cacheWrite`.
- **Conversation tokens** of a request: `promptTokens - nonMessageTokens`. **Other non-message tokens:** `nonMessageTokens - toolSchemaTokens`.
- **Tool output size:** UTF-8 bytes of the `text` blocks in a `toolResult` message.

## Consistency checks (fixture sanity)

- [ ] For every assistant request, `contextSnapshot.promptTokens` equals `input + cacheRead + cacheWrite`.
- [ ] For every request, `totalTokens` equals `input + output + cacheRead + cacheWrite`.
- [ ] For every request, `cost.total` equals the sum of the four cost parts, and each part matches the price table in `../README.md`.

## 1. Requests and tokens per model (TB0, TB1)

| Model | Requests | Input | Output | Cache read | Cache write | Total |
|---|---|---|---|---|---|---|
| `acme/large-1` | | | | | | |
| `acme/medium-1` | | | | | | |
| `acme/small-1` | | | | | | |
| **All** | | | | | | |

## 2. Cost per model (USD)

| Model | Cost |
|---|---|
| `acme/large-1` | |
| `acme/medium-1` | |
| `acme/small-1` | |
| **All** | |

## 3. Cache share

Cache read tokens as a share of prompt tokens, over all requests: ______

## 4. Context per request

| Session | Entry id | Prompt | Tool schemas | Other non-message | Conversation |
|---|---|---|---|---|---|
| main | `a0000004` | | | | |
| main | `a0000007` | | | | |
| main | `a000000a` | | | | |
| Explore | `b0000004` | | | | |
| Explore | `b0000006` | | | | |

## 5. Helper-call spend by purpose

| Purpose | Calls | Tokens | Cost (USD) |
|---|---|---|---|
| `title` | | | |
| `recap` | | | |

## 6. Tool output size by tool

| Tool | Calls | Bytes |
|---|---|---|
| `read` | | |
| `task` | | |
| `grep` | | |

## 7. Start-up cost

Prompt tokens of the first request: main session ______, Explore subagent ______.

## 8. Sessions

- Sessions: ______ (main: ______, subagent: ______)
- The Explore session's parent session id: ______

## Not covered by this fixture

Requests above 100k or 200k tokens, compactions, forks and rewritten files. Their fixtures arrive with TB4 and TB7.
