package omp_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/alecthomas/assert/v2"
	"pgregory.net/rapid"

	"github.com/nirjan-dev/lucius/domain/harness/omp"
	"github.com/nirjan-dev/lucius/domain/usage"
)

const autoHigh = `{"type":"thinking_level_change","timestamp":"2026-11-02T10:00:10Z","thinkingLevel":"high","configured":"auto"}`

func effortChange(level string) string {
	return fmt.Sprintf(`{"type":"thinking_level_change","timestamp":"2026-11-02T10:00:05Z","thinkingLevel":%q}`, level)
}

func efforts(requests []usage.Request) []usage.Effort {
	levels := make([]usage.Effort, len(requests))
	for i, r := range requests {
		levels[i] = r.Effort
	}
	return levels
}

func TestReportReasoningByEffortInPeriod(t *testing.T) {
	const measured = `{"type":"message","timestamp":"2026-11-02T10:01:20Z","message":{"role":"assistant","provider":"acme","model":"large-1","usage":{"output":12,"reasoningTokens":8,"cost":{"total":0.0073125}}}}`
	sessions := singleSession([]string{autoHigh, assistantLarge1, harnessCallSmall1, measured, assistantMedium1})
	period := usage.Period{From: nov2At("10:01:20.000"), To: nov2At("10:02:05.000")}
	got, err := omp.Report(sessions, period)
	assert.NoError(t, err)
	assert.Equal(t, []usage.ReasoningTotals{
		{
			Model: "acme/large-1", Effort: "high", Requests: 1, Cost: 7_312_500, CostPerRequest: 7_312_500,
			MeasuredRequests: 1, ReasoningTokens: new(int64(8)), ReasoningShare: new(usage.BasisPoints(6667)),
		},
	}, got.Reasoning)
}

func TestReadSessionsReasoningTokens(t *testing.T) {
	cases := []struct {
		name, field string
		want        *int64
	}{
		{"measured", `,"reasoningTokens":3`, new(int64(3))},
		{"all output", `,"reasoningTokens":8`, new(int64(8))},
		{"explicit zero", `,"reasoningTokens":0`, new(int64(0))},
		{"missing", "", nil},
		{"null", `,"reasoningTokens":null`, nil},
		{"negative", `,"reasoningTokens":-1`, nil},
		{"fraction", `,"reasoningTokens":1.5`, nil},
		{"quoted number", `,"reasoningTokens":"3"`, nil},
		{"wrong shape", `,"reasoningTokens":{"tokens":3}`, nil},
		{"overflow", `,"reasoningTokens":9223372036854775808`, nil},
		{"above output", `,"reasoningTokens":9`, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// A malformed count must not discard either request or its cost.
			tokens := `{"output":8` + tc.field + `,"cost":{"total":0.001}}`
			reply := `{"type":"message","timestamp":"2026-11-02T10:00:30Z","message":{"role":"assistant","provider":"acme","model":"a","stopReason":"error","content":[{"type":"thinking","thinking":"private"}],"usage":` + tokens + `}}`
			call := `{"type":"model_usage","timestamp":"2026-11-02T10:00:31Z","purpose":"title","provider":"acme","model":"b","usage":` + tokens + `}`
			got, err := omp.ReadSessions(singleSession([]string{reply, call}), usage.Period{})
			assert.NoError(t, err)
			assert.Equal(t, []usage.Request{
				{SessionID: "s1", Model: "acme/a", FirstAssistant: true, EndReason: usage.FailedReason, Output: 8, ReasoningTokens: tc.want, Cost: 1_000_000},
				{SessionID: "s1", Model: "acme/b", Purpose: "title", Output: 8, ReasoningTokens: tc.want, Cost: 1_000_000},
			}, got.Requests)
		})
	}
}

func TestReadSessionsReasoningEffort(t *testing.T) {
	const modelChange = `{"type":"model_change","timestamp":"2026-11-02T10:01:25Z","model":"acme/medium-1"}`
	// Both changes predate the period. The second has an earlier clock
	// time but supersedes the first in file order. A subagent starts fresh.
	sessions := singleSession([]string{
		autoHigh, assistantLarge1, userAt, harnessCallSmall1, assistantLarge2,
		modelChange, compaction1, thinking, assistantMedium1, effortChange("off"), assistantLarge1Aborted,
		taskHeader, withEntryID(assistantLarge2, "t1"),
	})
	got, err := omp.ReadSessions(sessions, usage.Period{From: nov2At("10:00:31.000")})
	assert.NoError(t, err)
	assert.Equal(t, []usage.Effort{"", "high", "high", "off", ""}, efforts(got.Requests))
}

func TestReadSessionsUnresolvedEffortClearsPreviousLevel(t *testing.T) {
	for _, fields := range []string{`"configured":"high"`, `"thinkingLevel":null`, `"thinkingLevel":42`, `"thinkingLevel":"auto"`, `"thinkingLevel":"inherit"`, `"thinkingLevel":"unrecognised"`} {
		t.Run(fields, func(t *testing.T) {
			change := `{"type":"thinking_level_change","timestamp":"2026-11-02T10:00:20Z",` + fields + `}`
			got, err := omp.ReadSessions(singleSession([]string{autoHigh, change, assistantLarge1}), usage.Period{})
			assert.NoError(t, err)
			assert.Equal(t, []usage.Effort{""}, efforts(got.Requests))
		})
	}
}

func TestPropertyEffortAppliesUntilNextChange(t *testing.T) {
	// Generate runs of requests with an assigned level, then encode just
	// one change per run, including runs superseded before any request.
	levels := rapid.SampledFrom([]string{"off", "minimal", "low", "medium", "high", "xhigh", "max", "persistent"})
	rapid.Check(t, func(t *rapid.T) {
		var lines []string
		var want []usage.Effort
		for range rapid.IntRange(1, 5).Draw(t, "runs") {
			level := levels.Draw(t, "effort")
			lines = append(lines, effortChange(level))
			for range rapid.IntRange(0, 4).Draw(t, "requests") {
				lines = append(lines, assistantWithoutID)
				want = append(want, usage.Effort(level))
			}
		}
		got, err := omp.ReadSessions(singleSession(lines), usage.Period{})
		if err != nil {
			t.Fatal(err)
		}
		if actual := efforts(got.Requests); !slices.Equal(want, actual) {
			t.Fatalf("want efforts %v, got %v", want, actual)
		}
	})
}
