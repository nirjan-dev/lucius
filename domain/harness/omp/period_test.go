package omp_test

import (
	"io/fs"
	"testing"
	"testing/fstest"
	"time"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/harness/omp"
	"github.com/nirjan-dev/lucius/domain/usage"
)

func TestReportForAPeriod(t *testing.T) {
	// header1 at 10:00:00, then large-1 at 10:00:30, large-1 at 10:01:20,
	// medium-1 at 10:02:05 and the small-1 harness call at 10:02:10.
	session := fstest.MapFS{mainSessionPath: file(header1, assistantLarge1, assistantLarge2, assistantMedium1, harnessCallSmall1)}

	cases := []struct {
		name       string
		sessions   fs.FS
		period     usage.Period
		wantModels []usage.ModelTotals
	}{
		{
			name:       "a request that finished exactly at the start counts; one before it doesn't",
			sessions:   session,
			period:     usage.Period{From: nov2At("10:01:20.000")},
			wantModels: []usage.ModelTotals{large2Totals, medium1Totals, small1Totals},
		},
		{
			name:       "the start is exact to the millisecond",
			sessions:   session,
			period:     usage.Period{From: nov2At("10:00:30.001")},
			wantModels: []usage.ModelTotals{large2Totals, medium1Totals, small1Totals},
		},
		{
			name:       "a request that finished exactly at the end doesn't count",
			sessions:   session,
			period:     usage.Period{To: nov2At("10:02:05.000")},
			wantModels: []usage.ModelTotals{large1And2Totals},
		},
		{
			name:       "a session that started before the period counts its requests inside it",
			sessions:   session,
			period:     usage.Period{From: nov2At("10:01:00.000"), To: nov2At("10:02:06.000")},
			wantModels: []usage.ModelTotals{large2Totals, medium1Totals},
		},
		{
			name:       "a harness call counts by its own time",
			sessions:   session,
			period:     usage.Period{From: nov2At("10:02:06.000")},
			wantModels: []usage.ModelTotals{small1Totals},
		},
		{
			name:       "a period with no requests in it has no models",
			sessions:   session,
			period:     usage.Period{From: nov2At("10:03:00.000"), To: nov2At("10:04:00.000")},
			wantModels: []usage.ModelTotals{},
		},
		{
			name:       "a request's time is its entry's timestamp, not its message's",
			sessions:   fstest.MapFS{mainSessionPath: file(header1, assistantEntryAfterMessage, assistantEntryBeforeMessage)},
			period:     usage.Period{From: nov2At("10:01:00.000")},
			wantModels: []usage.ModelTotals{large2Totals},
		},
		{
			name:       "a request without a usable timestamp is skipped, even with no period",
			sessions:   fstest.MapFS{mainSessionPath: file(header1, assistantLarge1, assistantNoTimestamp, assistantBadTimestamp)},
			period:     usage.Period{},
			wantModels: onlyLarge1.Models,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := omp.Report(tc.sessions, tc.period)
			assert.NoError(t, err)
			assert.Equal(t, tc.wantModels, got.Models)
			// The report says which period it covers: the one it was given.
			assert.Equal(t, tc.period, got.Period)
			assert.Equal(t, tc.wantModels == nil, got.Models == nil, "Models is nil")
		})
	}
}

// nov2At is a time on 2 November 2026 in UTC, the day of the test sessions,
// written as hh:mm:ss.mmm.
func nov2At(clock string) *time.Time {
	t, err := time.Parse(time.RFC3339Nano, "2026-11-02T"+clock+"Z")
	if err != nil {
		panic(err)
	}
	return &t
}

// One model's totals for the test requests, alone or together.
var (
	large1And2Totals = usage.ModelTotals{Model: "acme/large-1", Requests: 2, Input: 1500, Output: 300, CacheRead: 7000, CacheWrite: 450, TotalTokens: 9250, Cost: 21_312_500, CacheHitRate: 7821}
	large2Totals     = usage.ModelTotals{Model: "acme/large-1", Requests: 1, Input: 500, Output: 100, CacheRead: 4000, CacheWrite: 50, TotalTokens: 4650, Cost: 7_312_500, CacheHitRate: 8791}
	medium1Totals    = usage.ModelTotals{Model: "acme/medium-1", Requests: 1, Input: 700, Output: 150, CacheRead: 2000, CacheWrite: 300, TotalTokens: 3150, Cost: 4_050_000, CacheHitRate: 6667}
	small1Totals     = usage.ModelTotals{Model: "acme/small-1", Requests: 1, Input: 600, Output: 20, TotalTokens: 620, Cost: 700_000}
)
