package specifications

import (
	"embed"
	"io/fs"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/usage"
)

// Test data and assertions for ReportSpecification, kept apart so report.go
// reads as the specification alone.

//go:embed testdata
var testdata embed.FS

// Reports are ordered by cost, then total tokens, then model name.

var everyRequest = []usage.ModelTotals{
	{
		Model: "acme/large-1", Requests: 4,
		Input: 5300, Output: 1350, CacheRead: 13800, CacheWrite: 5200, TotalTokens: 25650,
		Cost:         99_650_000, // $0.09965
		CacheHitRate: 5679,       // 13800 / 24300 = 56.790…%
	},
	{
		Model: "acme/medium-1", Requests: 3,
		Input: 3300, Output: 950, CacheRead: 5500, CacheWrite: 13800, TotalTokens: 23550,
		Cost:         51_700_000, // $0.0517
		CacheHitRate: 2434,       // 5500 / 22600 = 24.336…%, rounded up
	},
	{
		Model: "acme/small-1", Requests: 3,
		Input: 4100, Output: 140, CacheRead: 0, CacheWrite: 0, TotalTokens: 4240,
		Cost:         4_800_000, // $0.0048
		CacheHitRate: 0,
	},
}

// The blog session's main request and its title helper call; medium-1 was
// only used in shop, so it has no row.
var blogRequestsOnly = []usage.ModelTotals{
	{
		Model: "acme/large-1", Requests: 1,
		Input: 2000, Output: 600, CacheRead: 0, CacheWrite: 4000, TotalTokens: 6600,
		Cost:         50_000_000, // $0.05
		CacheHitRate: 0,          // no cache reads
	},
	{
		Model: "acme/small-1", Requests: 1,
		Input: 500, Output: 20, CacheRead: 0, CacheWrite: 0, TotalTokens: 520,
		Cost:         600_000, // $0.0006
		CacheHitRate: 0,
	},
}

func happyPathSessions(t *testing.T) fs.FS {
	t.Helper()
	sessions, err := fs.Sub(testdata, "testdata/omp/happy-path/sessions")
	assert.NoError(t, err)
	return sessions
}

func assertPeriodHasNoStartOrEnd(t *testing.T, period usage.Period) {
	t.Helper()
	assert.Zero(t, period.From, "period start")
	assert.Zero(t, period.To, "period end")
}

// nowTolerance is how far a report's "now" may lie from the test's: the report
// takes its own reading of the clock while it runs, and may round it.
const nowTolerance = 10 * time.Second

func assertPeriodStartsAgoAndEndsNow(t *testing.T, ago time.Duration, period usage.Period) {
	t.Helper()
	assert.NotZero(t, period.To, "period end")
	assert.NotZero(t, period.From, "period start")

	end, start := *period.To, *period.From
	assert.True(t, time.Since(end).Abs() <= nowTolerance, "period end %s is not now", end)
	assert.Equal(t, ago, end.Sub(start), "period from %s to %s", start, end)
}
