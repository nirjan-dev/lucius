package omp_test

import (
	"fmt"
	"strings"
)

// Test inputs: single omp session lines in omp 19.1.1's real shapes, cut down
// to the fields Lucius reads. Join them with "\n" to build a session file.
// Token counts differ per field so a swapped field fails a test.

// Headers: the second line of every session file.
const (
	header1 = `{"type":"session","version":3,"id":"s1","timestamp":"2026-11-02T10:00:00.000Z","cwd":"/srv/dev/shop"}`
	header2 = `{"type":"session","version":3,"id":"s2","timestamp":"2026-11-03T09:00:00.000Z","cwd":"/srv/dev/blog"}`

	headerWithoutID = `{"type":"session","version":3,"timestamp":"2026-11-02T10:00:00.000Z","cwd":"/srv/dev/shop"}`

	// header2 with its timestamp missing, or not a time.
	header2NoTimestamp  = `{"type":"session","version":3,"id":"s2","cwd":"/srv/dev/blog"}`
	header2BadTimestamp = `{"type":"session","version":3,"id":"s2","timestamp":"yesterday","cwd":"/srv/dev/blog"}`
)

// A parent link can mean delegation, a fork or a continuation. Older
// headers don't say which. The file name need not match the agent name.
const (
	linkedHeaderFields = `{"type":"session","version":3,"id":"s3","timestamp":"2026-11-02T10:00:01.000Z","cwd":"/srv/dev/shop","parentSession":"/sessions/` + mainSessionPath + `"`
	legacyHeader       = linkedHeaderFields + `}`
	taskHeader         = linkedHeaderFields + `,"forkTrigger":"task"}`
	forkHeader         = linkedHeaderFields + `,"forkTrigger":"fork"}`
	retryHeader        = linkedHeaderFields + `,"forkTrigger":"retry"}`
	continuationHeader = linkedHeaderFields + `,"continuationOf":"s1"}`

	initUnnamed  = `{"type":"session_init","id":"i1","timestamp":"2026-11-02T10:00:02.000Z","modelRole":"smol"}`
	initScout    = `{"type":"session_init","id":"i2","timestamp":"2026-11-02T10:00:03.000Z","agent":"CodeScout","modelRole":"smol"}`
	initReviewer = `{"type":"session_init","id":"i3","timestamp":"2026-11-02T10:00:06.000Z","agent":"reviewer"}`
)

// taskWithParent is a subagent header. omp can record the parent by ID or
// by the path its session file had when the task was started.
func taskWithParent(id, parent string) string {
	return fmt.Sprintf(`{"type":"session","version":3,"id":%q,"timestamp":"2026-11-02T10:00:05.000Z","cwd":"/srv/dev/shop","parentSession":%q,"forkTrigger":"task"}`, id, parent)
}

// Delegation can change the working directory without changing the parent link.
var blogTaskHeader = strings.Replace(taskHeader, "/srv/dev/shop", "/srv/dev/blog", 1)

// Requests: assistant messages. Each entry's timestamp is when omp recorded
// the finished request, on 2 November 2026 after header1's 10:00:00.
const (
	// acme/large-1 at 10:00:30: input 1000, output 200, cacheRead 3000, cacheWrite 400; cost $0.014.
	assistantLarge1 = `{"type":"message","id":"e4","parentId":"e3","timestamp":"2026-11-02T10:00:30.000Z","message":{"role":"assistant","provider":"acme","model":"large-1","usage":{"input":1000,"output":200,"cacheRead":3000,"cacheWrite":400,"cost":{"total":0.014}}}}`
	// acme/large-1 again at 10:01:20: input 500, output 100, cacheRead 4000, cacheWrite 50; cost $0.0073125.
	assistantLarge2 = `{"type":"message","id":"e6","parentId":"e5","timestamp":"2026-11-02T10:01:20.000Z","message":{"role":"assistant","provider":"acme","model":"large-1","usage":{"input":500,"output":100,"cacheRead":4000,"cacheWrite":50,"cost":{"total":0.0073125}}}}`
	// acme/medium-1 at 10:02:05: input 700, output 150, cacheRead 2000, cacheWrite 300; cost $0.00405.
	assistantMedium1 = `{"type":"message","id":"e8","parentId":"e7","timestamp":"2026-11-02T10:02:05.000Z","message":{"role":"assistant","provider":"acme","model":"medium-1","usage":{"input":700,"output":150,"cacheRead":2000,"cacheWrite":300,"cost":{"total":0.00405}}}}`
)

// withEntryID gives a line its own ID. Lines with the same ID and time are
// copies of one entry, even in different sessions.
func withEntryID(line, id string) string {
	before, rest, _ := strings.Cut(line, `"id":"`)
	_, after, _ := strings.Cut(rest, `"`)
	return before + `"id":"` + id + `"` + after
}

// Forks made after header1's requests. omp copies the earlier entries
// unchanged, then adds the fork's own replies.
var (
	lateForkHeader  = strings.Replace(forkHeader, "10:00:01", "10:02:30", 1)
	laterForkHeader = strings.NewReplacer(`"id":"s3"`, `"id":"s4"`, "10:00:01", "10:03:30").Replace(forkHeader)

	forkReply      = strings.NewReplacer(`"id":"c8"`, `"id":"f1"`, "10:02:05", "10:03:00").Replace(assistantMedium1NoToolSchemas)
	laterForkReply = strings.NewReplacer(`"id":"c8"`, `"id":"f2"`, "10:02:05", "10:04:00").Replace(assistantMedium1NoToolSchemas)
)

// Requests with and without a context composition. omp writes a
// contextSnapshot on every request that finished (stopReason toolUse or
// stop) and none on aborted or failed ones. Its promptTokens equals input +
// cacheRead + cacheWrite; nonMessageTokens includes toolSchemaTokens.
const (
	// assistantLarge1's usage (prompt 4400) with a snapshot: tool definitions
	// 2200, instructions 3520 - 2200 = 1320, so messages 4400 - 3520 = 880;
	// exactly 50%, 30% and 20%.
	assistantLarge1WithSnapshot = `{"type":"message","id":"c4","parentId":"e3","timestamp":"2026-11-02T10:00:30.000Z","message":{"role":"assistant","provider":"acme","model":"large-1","usage":{"input":1000,"output":200,"cacheRead":3000,"cacheWrite":400,"cost":{"total":0.014}},"stopReason":"toolUse","contextSnapshot":{"promptTokens":4400,"nonMessageTokens":3520,"toolSchemaTokens":2200,"compactionEpoch":0}}}`
	// assistantLarge2's usage: prompt 4550 minus 3500 non-message tokens leaves 1050.
	assistantLarge2WithSnapshot = `{"type":"message","id":"c7","parentId":"e5","timestamp":"2026-11-02T10:01:20.000Z","message":{"role":"assistant","provider":"acme","model":"large-1","usage":{"input":500,"output":100,"cacheRead":4000,"cacheWrite":50,"cost":{"total":0.0073125}},"stopReason":"toolUse","contextSnapshot":{"promptTokens":4550,"nonMessageTokens":3500,"toolSchemaTokens":2200,"compactionEpoch":0}}}`
	// assistantMedium1's usage (prompt 3000) on a model that loads tool
	// schemas on demand: tool definitions 0, instructions 2500, messages 500.
	assistantMedium1NoToolSchemas = `{"type":"message","id":"c8","parentId":"e7","timestamp":"2026-11-02T10:02:05.000Z","message":{"role":"assistant","provider":"acme","model":"medium-1","usage":{"input":700,"output":150,"cacheRead":2000,"cacheWrite":300,"cost":{"total":0.00405}},"stopReason":"stop","contextSnapshot":{"promptTokens":3000,"nonMessageTokens":2500,"toolSchemaTokens":0,"compactionEpoch":0}}}`
	// acme/large-1 at 10:01:20, aborted after sending its prompt: input 300,
	// nothing else; cost $0.0015; no snapshot.
	assistantLarge1Aborted = `{"type":"message","id":"c6","parentId":"e5","timestamp":"2026-11-02T10:01:20.000Z","message":{"role":"assistant","content":[],"provider":"acme","model":"large-1","usage":{"input":300,"output":0,"cacheRead":0,"cacheWrite":0,"cost":{"total":0.0015}},"stopReason":"aborted","errorMessage":"Request was aborted"}}`
)

// Compactions: compaction entries, in omp 19.6.0's real shape. tokensBefore
// is the provider's count of the last request (prompt plus output);
// tokensAfter is omp's estimate. The summary is model-written text.
const (
	// At 10:02:20, after harnessCallSmall1: before 4650, after 1200.
	compaction1 = `{"type":"compaction","id":"c10","parentId":"e9","timestamp":"2026-11-02T10:02:20.000Z","shortSummary":"Added a price filter to the product list.","firstKeptEntryId":"e6","tokensBefore":4650,"tokensAfter":1200,"method":"snapcompact","fromExtension":false}`
)

// Harness calls: model_usage entries. Unlike assistant messages, provider,
// model and usage sit at the top level of the line, not under "message".
const (
	// acme/small-1 at 10:02:10, purpose title: input 600, output 20, no cache; cost $0.0007.
	harnessCallSmall1 = `{"type":"model_usage","id":"e9","parentId":"e8","timestamp":"2026-11-02T10:02:10.000Z","purpose":"title","provider":"acme","model":"small-1","usage":{"input":600,"output":20,"cacheRead":0,"cacheWrite":0,"cost":{"total":0.0007}},"completion":{"reply":"<title>Add price filter</title>"}}`
)

var (
	assistantWithoutID        = strings.Replace(assistantLarge1, `"id":"e4",`, "", 1)
	harnessCallWithoutID      = strings.Replace(harnessCallSmall1, `"id":"e9",`, "", 1)
	harnessCallWithoutPurpose = strings.Replace(harnessCallSmall1, `"purpose":"title",`, "", 1)
)

// harnessCallWithPurpose keeps the usage of harnessCallSmall1 but changes
// what omp recorded the call was for.
func harnessCallWithPurpose(purpose string) string {
	return strings.Replace(harnessCallSmall1, `"purpose":"title"`, `"purpose":"`+purpose+`"`, 1)
}

// Requests whose entry timestamp and message timestamp (epoch milliseconds)
// fall on different sides of 10:01:00, so a test shows which one is the
// request's time. In real sessions the message's time is when the reply
// started, so it is never later than the entry's.
const (
	// assistantLarge2's usage; entry at 10:01:20, message at 10:00:00.
	assistantEntryAfterMessage = `{"type":"message","id":"p1","parentId":"e3","timestamp":"2026-11-02T10:01:20.000Z","message":{"role":"assistant","provider":"acme","model":"large-1","timestamp":1793613600000,"usage":{"input":500,"output":100,"cacheRead":4000,"cacheWrite":50,"cost":{"total":0.0073125}}}}`
	// assistantLarge1's usage; entry at 10:00:30, message at 10:01:30.
	assistantEntryBeforeMessage = `{"type":"message","id":"p2","parentId":"p1","timestamp":"2026-11-02T10:00:30.000Z","message":{"role":"assistant","provider":"acme","model":"large-1","timestamp":1793613690000,"usage":{"input":1000,"output":200,"cacheRead":3000,"cacheWrite":400,"cost":{"total":0.014}}}}`
)

// Requests without a usable time: assistantMedium1's usage with the entry
// timestamp missing, or not a time.
const (
	assistantNoTimestamp  = `{"type":"message","id":"q1","parentId":"e3","message":{"role":"assistant","provider":"acme","model":"medium-1","usage":{"input":700,"output":150,"cacheRead":2000,"cacheWrite":300,"cost":{"total":0.00405}}}}`
	assistantBadTimestamp = `{"type":"message","id":"q2","parentId":"q1","timestamp":"yesterday","message":{"role":"assistant","provider":"acme","model":"medium-1","usage":{"input":700,"output":150,"cacheRead":2000,"cacheWrite":300,"cost":{"total":0.00405}}}}`
)

// Untimed lines never contribute requests or tool calls.
const (
	title            = `{"type":"title","v":1,"title":"Add price filter","source":"auto","updatedAt":"2026-11-02T10:00:31.000Z","pad":"   "}`
	modelChg         = `{"type":"model_change","id":"e1","parentId":null,"model":"acme/large-1"}`
	thinking         = `{"type":"thinking_level_change","id":"e2","parentId":"e1","thinkingLevel":"medium","configured":"medium"}`
	user             = `{"type":"message","id":"e3","parentId":"e2","message":{"role":"user","content":[{"type":"text","text":"Add a price filter."}]}}`
	untimedToolStart = `{"type":"custom","id":"e5","parentId":"e4","customType":"tool_execution_start","data":{"toolCallId":"call_01","toolName":"read"}}`
	result           = `{"type":"message","id":"e7","parentId":"e6","message":{"role":"toolResult","toolCallId":"call_01","toolName":"read","content":[{"type":"text","text":"export const price = 100;"}],"isError":false}}`
)

// The request declaring a tool call and its execution records have
// different times. Only the declaration counts as a call.
const (
	readReply = `{"type":"message","id":"e4","timestamp":"2026-11-02T10:00:30.000Z","message":{"role":"assistant","provider":"acme","model":"large-1","timestamp":1793613606000,"content":[{"type":"toolCall","id":"call_01","name":"read"}],"stopReason":"toolUse"}}`
	readStart = `{"type":"custom","id":"e5","timestamp":"2026-11-02T10:00:31.000Z","customType":"tool_execution_start","data":{"toolCallId":"call_01","toolName":"read","startedAt":"2026-11-02T10:00:31.000Z"}}`
)

// A user prompt and a tool result have the same type as an assistant
// reply ("message"), but different roles.
const (
	userAt   = `{"type":"message","id":"u1","parentId":"e2","timestamp":"2026-11-02T10:00:20.000Z","message":{"role":"user","content":[{"type":"text","text":"Add a price filter."}]}}`
	resultAt = `{"type":"message","id":"u2","parentId":"e5","timestamp":"2026-11-02T10:00:40.000Z","message":{"role":"toolResult","toolCallId":"call_01","toolName":"read","content":[{"type":"text","text":"export const price = 100;"}],"isError":false}}`
)

// Malformed lines.
const (
	truncated = `{"type":"message","id":"e9","parentId":"e8","message":{"role":"assis` // cut off mid-write
	notJSON   = `this is not json`

	// Valid JSON with a known type and a usable time, but a field that isn't
	// the number Lucius reads.
	assistantTextInput   = `{"type":"message","id":"m1","parentId":"e3","timestamp":"2026-11-02T10:01:00.000Z","message":{"role":"assistant","provider":"acme","model":"medium-1","usage":{"input":"lots","output":150,"cacheRead":2000,"cacheWrite":300,"cost":{"total":0.00405}}}}`
	compactionTextTokens = `{"type":"compaction","id":"m2","parentId":"e9","timestamp":"2026-11-02T10:02:30.000Z","tokensBefore":"many","tokensAfter":1200}`
)

// longToolResult is a tool result line of at least size bytes. Real sessions
// have lines up to about 659 KB, past bufio.Scanner's default limit
// (bufio.MaxScanTokenSize, 64 KiB).
func longToolResult(size int) string {
	const chunk = `export const price = 100;\n` // raw string: `\n` is a JSON escape here
	text := strings.Repeat(chunk, size/len(chunk)+1)
	return `{"type":"message","id":"e7","parentId":"e6","message":{"role":"toolResult","toolCallId":"call_01","toolName":"read","content":[{"type":"text","text":"` + text + `"}],"isError":false}}`
}

// A sessions folder as omp lays it out, with paths relative to the folder
// --local points at. A main session is <cwd>/<stem>.jsonl; the directory
// <cwd>/<stem>/ holds its subagent sessions and other files omp writes.
const (
	mainSessionPath   = "--srv-dev-shop--/2026-11-02T10-00-00-000Z_s1.jsonl"
	sessionDir        = "--srv-dev-shop--/2026-11-02T10-00-00-000Z_s1/"
	secondSessionPath = "--srv-dev-blog--/2026-11-03T09-00-00-000Z_s2.jsonl" // pairs with header2
)

// decoy is a whole session with one request. It fills files Report must not
// read, so reading one changes the totals instead of passing unnoticed.
const decoy = header2 + "\n" + assistantMedium1 + "\n"

// notSessions are the kinds of file found next to sessions in a real omp
// folder (names made up, shapes real), each holding decoy.
var notSessions = map[string]string{
	"--srv-dev-shop--/.2026-11-02T10-00-00-000Z_s1.jsonl.lock.os": decoy, // lock file
	sessionDir + ".Explore.jsonl.lock.os":                         decoy, // a subagent's lock file
	sessionDir + "blobs/42-7kq3vx9m2abc1":                         decoy, // content blob: no extension
	sessionDir + "local/0.log":                                    decoy, // scratch output
	sessionDir + "Explore.md":                                     decoy, // a subagent's final answer
	sessionDir + "url-search/4mz8q1wr7c2kd.json":                  decoy, // fetched page: .json, not .jsonl
}

// editLogPath is omp's edit log: a .jsonl file that is not a session. Its
// lines record file edits; none is a request, so reading it leaves the totals
// unchanged.
const (
	editLogPath = sessionDir + "changes.jsonl"
	editLog     = `{"type":"change","agent":"main","at":"2026-11-02T10:00:21.000Z","tool":"edit","path":"src/products.ts","base":"a1b2c3","sum":"d4e5f6","edit":"+export const minPrice = 0;"}` + "\n"
)
