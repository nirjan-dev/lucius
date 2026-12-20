# omp fixtures

Everything here is synthetic: written for the tests, never copied from a real transcript, prompt, path or account (see `AGENTS.md`). The provider `acme` and its models are made up.

Each fixture directory mirrors omp's on-disk layout, so the collector can be pointed at its `sessions/` directory unchanged:

```text
<fixture>/sessions/<encoded-cwd>/<timestamp>_<session-id>.jsonl      main session
<fixture>/sessions/<encoded-cwd>/<timestamp>_<session-id>/<Agent>.jsonl   subagent sessions
```

The format follows omp 19.1.1 (`omp://session.md`): a 256-byte `title` slot line, the `session` header, then entries with `id`, `parentId`, `timestamp` and `runtime.version`. Assistant `message` entries carry `usage` and `contextSnapshot`; `model_usage` entries are helper calls. A subagent's header points at its parent through `parentSession` (the parent file's absolute path).

## Fixtures

| Fixture | Covers |
|---|---|
| [`basic/`](basic/) | One main session with three requests, a `read` and a `task` tool call, two helper calls (`title`, `recap`), and one subagent session with two requests and a `grep` call. Includes text (prompts, thinking, tool output, a system prompt, helper replies) so tests can check that no text leaves the parser. |
| [`specifications/testdata/omp/happy-path/`](../../specifications/testdata/omp/happy-path/) | The report spec's sessions folder. Two working directories: a main session with five requests over `large-1` and `medium-1` (one of them aborted, with no usage and no context snapshot), two helper calls (`title`, `recap`) and a `task` call that starts an `Explore` subagent (two `medium-1` requests, with a `compaction` between them); and a second session with one `large-1` request and a `title` helper call. Also holds files omp keeps next to sessions that are not sessions: a content blob and the `changes.jsonl` edit log. Lock files (`.…lock.os`) are left out because `go:embed` skips dot files; unit tests cover them. |

Later fixtures are added by the tracer bullet that needs them (forks, compaction, rewritten files, requests above 100k and 200k tokens).

## Prices used for `usage.cost`

USD per million tokens. omp stores cost per request, so these only matter when checking a fixture's `cost` fields by hand.

| Model | Input | Output | Cache read | Cache write |
|---|---|---|---|---|
| `acme/large-1` | 5 | 25 | 0.5 | 6.25 |
| `acme/medium-1` | 2 | 10 | 0.2 | 2.5 |
| `acme/small-1` | 1 | 5 | 0.1 | 1.25 |

## Expected values

Each fixture has an `EXPECTED.md` worked out by hand from the JSONL, not by running Lucius. Tests take their expected values from it, so it stays an independent source of truth. When a fixture changes, redo the affected numbers by hand.
