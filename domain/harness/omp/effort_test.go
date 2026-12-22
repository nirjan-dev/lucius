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
	sessions := singleSession([]string{autoHigh, assistantLarge1, harnessCallSmall1, assistantLarge2, assistantMedium1})
	period := usage.Period{From: nov2At("10:01:20.000"), To: nov2At("10:02:05.000")}
	got, err := omp.Report(sessions, period)
	assert.NoError(t, err)
	assert.Equal(t, []usage.ReasoningTotals{
		{Model: "acme/large-1", Effort: "high", Requests: 1, Cost: 7_312_500, CostPerRequest: 7_312_500},
	}, got.Reasoning)
}

func TestReadSessionsReasoningEffort(t *testing.T) {
	const modelChange = `{"type":"model_change","timestamp":"2026-11-02T10:01:25Z","model":"acme/medium-1"}`
	// Both changes predate the period. The second has an earlier clock
	// time but supersedes the first in file order. A subagent starts fresh.
	sessions := singleSession([]string{
		autoHigh, assistantLarge1, userAt, harnessCallSmall1, assistantLarge2,
		modelChange, compaction1, thinking, assistantMedium1, effortChange("off"), assistantLarge1Aborted,
		taskHeader, assistantLarge2,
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
				lines = append(lines, assistantLarge1)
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
