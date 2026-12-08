package omp_test

// Test inputs: single omp session lines in omp 19.1.1's real shapes, cut down
// to the fields Lucius reads. Join them with "\n" to build a session file.
// Token counts differ per field so a swapped field fails a test.

// Headers: the second line of every session file.
const (
	header1 = `{"type":"session","version":3,"id":"s1","timestamp":"2026-11-02T10:00:00.000Z","cwd":"/srv/dev/shop"}`
	header2 = `{"type":"session","version":3,"id":"s2","timestamp":"2026-11-03T09:00:00.000Z","cwd":"/srv/dev/blog"}`
)

// Requests: assistant messages.
const (
	// acme/large-1: input 1000, output 200, cacheRead 3000, cacheWrite 400.
	assistantLarge1 = `{"type":"message","id":"e4","parentId":"e3","message":{"role":"assistant","provider":"acme","model":"large-1","usage":{"input":1000,"output":200,"cacheRead":3000,"cacheWrite":400}}}`
	// acme/large-1 again: input 500, output 100, cacheRead 4000, cacheWrite 50.
	assistantLarge2 = `{"type":"message","id":"e6","parentId":"e5","message":{"role":"assistant","provider":"acme","model":"large-1","usage":{"input":500,"output":100,"cacheRead":4000,"cacheWrite":50}}}`
	// acme/medium-1: input 700, output 150, cacheRead 2000, cacheWrite 300.
	assistantMedium1 = `{"type":"message","id":"e8","parentId":"e7","message":{"role":"assistant","provider":"acme","model":"medium-1","usage":{"input":700,"output":150,"cacheRead":2000,"cacheWrite":300}}}`
)

// Lines that are not Requests and should be skipped.
const (
	title    = `{"type":"title","v":1,"title":"Add price filter","source":"auto","updatedAt":"2026-11-02T10:00:31.000Z","pad":"   "}`
	modelChg = `{"type":"model_change","id":"e1","parentId":null,"model":"acme/large-1"}`
	thinking = `{"type":"thinking_level_change","id":"e2","parentId":"e1","thinkingLevel":"medium","configured":"medium"}`
	user     = `{"type":"message","id":"e3","parentId":"e2","message":{"role":"user","content":[{"type":"text","text":"Add a price filter."}]}}`
	toolUse  = `{"type":"custom","id":"e5","parentId":"e4","customType":"tool_execution_start","data":{"toolCallId":"call_01","toolName":"read"}}`
	result   = `{"type":"message","id":"e7","parentId":"e6","message":{"role":"toolResult","toolCallId":"call_01","toolName":"read","content":[{"type":"text","text":"export const price = 100;"}],"isError":false}}`
)

// Malformed lines.
const (
	truncated = `{"type":"message","id":"e9","parentId":"e8","message":{"role":"assis` // cut off mid-write
	notJSON   = `this is not json`
)
