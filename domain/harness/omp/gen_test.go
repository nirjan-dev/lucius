package omp_test

import (
	"bufio"
	"fmt"
	"testing/fstest"

	"pgregory.net/rapid"

	"github.com/nirjan-dev/lucius/domain/usage"
)

// Generators for property tests: omp lines built from known values, so a
// property can compare what omp.Report reads with what went in.

// genRequest is one generated request: the omp line that records it and the
// usage.Request Lucius should read back from that line.
type genRequest struct {
	line string
	want usage.Request
}

var (
	genModels   = []string{"large-1", "medium-1", "small-1"} // provider is always acme
	genPurposes = []string{"title", "recap", "composer-prediction", "web-search"}
)

// drawRequest generates an assistant message or a harness call (model_usage),
// with token counts up to 10,000 and a cost of up to $0.1 at nano-dollar
// precision, written the way omp writes it: a decimal number of dollars.
func drawRequest(t *rapid.T, i int) genRequest {
	model := rapid.SampledFrom(genModels).Draw(t, "model")
	in := rapid.Int64Range(0, 10_000).Draw(t, "input")
	out := rapid.Int64Range(0, 10_000).Draw(t, "output")
	cacheRead := rapid.Int64Range(0, 10_000).Draw(t, "cacheRead")
	cacheWrite := rapid.Int64Range(0, 10_000).Draw(t, "cacheWrite")
	cost := rapid.Int64Range(0, 100_000_000).Draw(t, "cost (nano-dollars)")

	usageJSON := fmt.Sprintf(`{"input":%d,"output":%d,"cacheRead":%d,"cacheWrite":%d,"cost":{"total":%d.%09d}}`,
		in, out, cacheRead, cacheWrite, cost/1_000_000_000, cost%1_000_000_000)

	var line string
	if rapid.Bool().Draw(t, "harness call") {
		purpose := rapid.SampledFrom(genPurposes).Draw(t, "purpose")
		line = fmt.Sprintf(`{"type":"model_usage","id":"g%d","timestamp":"2026-11-02T10:00:30.000Z","purpose":%q,"provider":"acme","model":%q,"usage":%s,"completion":{"reply":"A generated reply."}}`,
			i, purpose, model, usageJSON)
	} else {
		content := `{"type":"text","text":"A generated reply."}`
		if rapid.Bool().Draw(t, "tool call") {
			name := rapid.SampledFrom([]string{"read", "grep", "task"}).Draw(t, "tool")
			content = fmt.Sprintf(`{"type":"toolCall","id":"call_%d","name":%q}`, i, name)
		}
		line = fmt.Sprintf(`{"type":"message","id":"g%d","timestamp":"2026-11-02T10:00:30.000Z","message":{"role":"assistant","content":[%s],"provider":"acme","model":%q,"usage":%s}}`,
			i, content, model, usageJSON)
	}

	return genRequest{line: line, want: usage.Request{
		Model: "acme/" + model, Input: in, Output: out, CacheRead: cacheRead, CacheWrite: cacheWrite,
		Cost: usage.NanoUSD(cost),
	}}
}

// requestLinesGen generates up to 30 request lines, including none.
func requestLinesGen() *rapid.Generator[[]genRequest] {
	return rapid.Custom(func(t *rapid.T) []genRequest {
		n := rapid.IntRange(0, 30).Draw(t, "request count")
		rs := make([]genRequest, n)
		for i := range rs {
			rs[i] = drawRequest(t, i+1)
		}
		return rs
	})
}

// lines returns the omp lines of generated requests, in order.
func lines(rs []genRequest) []string {
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = r.line
	}
	return out
}

// requests returns what Lucius should read from generated requests, in order.
func requests(rs []genRequest) []usage.Request {
	out := make([]usage.Request, len(rs))
	for i, r := range rs {
		out[i] = r.want
	}
	return out
}

// noiseLineGen generates ignored lines, not timed tool records that may
// belong to a real call.
func noiseLineGen() *rapid.Generator[string] {
	return rapid.SampledFrom([]string{
		title, modelChg, thinking, user, untimedToolStart, result,
		notJSON, truncated, longToolResult(bufio.MaxScanTokenSize + 1),
	})
}

// insertNoise returns lines with up to 10 noise lines inserted at random
// positions. Requests keep their order.
func insertNoise(t *rapid.T, ls []string) []string {
	out := append([]string(nil), ls...)
	n := rapid.IntRange(0, 10).Draw(t, "noise lines")
	for i := range n {
		at := rapid.IntRange(0, len(out)).Draw(t, fmt.Sprintf("noise %d position", i))
		noise := noiseLineGen().Draw(t, fmt.Sprintf("noise %d", i))
		out = append(out[:at], append([]string{noise}, out[at:]...)...)
	}
	return out
}

// unfinishedLineGen generates a last line omp is still writing: cut off
// mid-JSON, or a complete request whose "\n" has not been written yet.
// Append it with unterminated.
func unfinishedLineGen() *rapid.Generator[string] {
	return rapid.OneOf(
		rapid.Just(truncated),
		rapid.Custom(func(t *rapid.T) string { return drawRequest(t, 0).line }),
	)
}

// sessionPaths are where omp puts session files: main sessions in two working
// directories and a subagent session one level down.
var sessionPaths = []string{
	mainSessionPath,
	secondSessionPath,
	sessionDir + "Explore.jsonl",
	"--srv-dev-shop--/2026-11-04T08-00-00-000Z_s4.jsonl",
	"--srv-dev-blog--/2026-11-05T08-00-00-000Z_s5.jsonl",
}

// headerFor is a session header with its own id for the i-th session file.
func headerFor(i int) string {
	return fmt.Sprintf(`{"type":"session","version":3,"id":"s%d","timestamp":"2026-11-02T10:00:00.000Z","cwd":"/srv/dev/shop"}`, i+1)
}

// splitAcrossFiles spreads lines over 1 to len(sessionPaths) session files,
// each starting with its own header. Lines keep their order within a file.
func splitAcrossFiles(t *rapid.T, ls []string) fstest.MapFS {
	n := rapid.IntRange(1, len(sessionPaths)).Draw(t, "session files")
	perFile := make([][]string, n)
	for i, l := range ls {
		f := rapid.IntRange(0, n-1).Draw(t, fmt.Sprintf("file of line %d", i))
		perFile[f] = append(perFile[f], l)
	}
	sessions := fstest.MapFS{}
	for i, fileLines := range perFile {
		sessions[sessionPaths[i]] = file(append([]string{headerFor(i)}, fileLines...)...)
	}
	return sessions
}
