package omp_test

import (
	"testing"
	"testing/fstest"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/harness/omp"
	"github.com/nirjan-dev/lucius/domain/usage"
)

func TestReportRejectsSelfLink(t *testing.T) {
	sessions := fstest.MapFS{
		mainSessionPath:              file(header1, assistantLarge1),
		sessionDir + "Explore.jsonl": file(taskWithParent("s3", "s3"), assistantMedium1),
	}

	got, err := omp.Report(sessions, usage.Period{})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), `session "s3" is its own parent`)
	assert.Zero(t, got)
}

func TestReportRejectsParentCycleOutsidePeriod(t *testing.T) {
	// Only the unrelated main session has a request in the period.
	sessions := fstest.MapFS{
		mainSessionPath:              file(header1, assistantMedium1),
		sessionDir + "Explore.jsonl": file(taskWithParent("s3", "s4"), assistantLarge1),
		sessionDir + "Review.jsonl":  file(taskWithParent("s4", "s3"), assistantLarge2),
	}

	got, err := omp.Report(sessions, usage.Period{From: nov2At("10:02:00.000")})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cycle")
	assert.Contains(t, err.Error(), "s3")
	assert.Contains(t, err.Error(), "s4")
	assert.Zero(t, got)
}

func TestReportSessionGroups(t *testing.T) {
	// Only the scout's title call and the parent's compaction fall in the period.
	sessions := fstest.MapFS{
		mainSessionPath:              file(header1, assistantLarge2, compaction1),
		sessionDir + "Explore.jsonl": file(legacyHeader, initScout, assistantMedium1, harnessCallSmall1),
	}
	got, err := omp.Report(sessions, usage.Period{From: nov2At("10:02:10.000")})
	assert.NoError(t, err)
	want := usage.SessionGroups{
		ByKind: []usage.SessionGroupTotals{
			{Name: "subagent", Sessions: 1, Requests: 1, Cost: 700_000},
		},
		ByAgent: []usage.SessionGroupTotals{
			{Name: "CodeScout", Sessions: 1, Requests: 1, Cost: 700_000},
		},
		ByProject: []usage.SessionGroupTotals{
			{Name: "shop", Sessions: 1, Requests: 1, Cost: 700_000},
		},
	}
	assert.Equal(t, want, got.SessionGroups)
}

func TestReportNestedSessions(t *testing.T) {
	const scoutPath = sessionDir + "Explore.jsonl"
	reviewHeader := taskWithParent("s4", "/sessions/"+scoutPath)
	sessions := fstest.MapFS{
		mainSessionPath:                     file(header1, assistantLarge2),
		scoutPath:                           file(legacyHeader, initScout, assistantLarge1),
		sessionDir + "Explore/Review.jsonl": file(reviewHeader, initReviewer, assistantMedium1, harnessCallSmall1),
	}
	shop := usage.Session{
		ID: "s1", Project: "shop", Kind: usage.MainSessionKind, StartedAt: *nov2At("10:00:00.000"),
	}
	scout := usage.Session{
		ID: "s3", ParentID: "s1", Project: "shop", Kind: usage.SubagentSessionKind,
		Agent: "CodeScout", StartedAt: *nov2At("10:00:01.000"),
	}
	reviewer := usage.Session{
		ID: "s4", ParentID: "s3", Project: "shop", Kind: usage.SubagentSessionKind,
		Agent: "reviewer", StartedAt: *nov2At("10:00:05.000"),
	}

	t.Run("both ancestors include the reviewer's reply and title once", func(t *testing.T) {
		got, err := omp.Report(sessions, usage.Period{})
		assert.NoError(t, err)
		want := []usage.SessionTotals{
			{Session: scout, Requests: 1, TotalTokens: 4600, Cost: 14_000_000, CostIncludingSubagents: 18_750_000},
			{Session: shop, Requests: 1, TotalTokens: 4650, Cost: 7_312_500, CostIncludingSubagents: 26_062_500},
			{Session: reviewer, Requests: 2, TotalTokens: 3770, Cost: 4_750_000, CostIncludingSubagents: 4_750_000},
		}
		assert.Equal(t, want, got.Sessions)
	})

	t.Run("the reviewer's reply reaches shop through the inactive scout", func(t *testing.T) {
		// Start at shop's reply, after the scout's. End just as the title finishes.
		period := usage.Period{From: nov2At("10:01:20.000"), To: nov2At("10:02:10.000")}
		got, err := omp.Report(sessions, period)
		assert.NoError(t, err)
		want := []usage.SessionTotals{
			{Session: shop, Requests: 1, TotalTokens: 4650, Cost: 7_312_500, CostIncludingSubagents: 11_362_500},
			{Session: reviewer, Requests: 1, TotalTokens: 3150, Cost: 4_050_000, CostIncludingSubagents: 4_050_000},
		}
		assert.Equal(t, want, got.Sessions)
	})
}

func TestReportSessions(t *testing.T) {
	sessions := fstest.MapFS{
		mainSessionPath:              file(header1, assistantLarge1, assistantLarge2, harnessCallSmall1, compaction1),
		sessionDir + "Explore.jsonl": file(taskHeader, initScout, assistantMedium1),
	}
	shop := usage.Session{
		ID: "s1", Project: "shop", Kind: usage.MainSessionKind, StartedAt: *nov2At("10:00:00.000"),
	}
	scout := usage.Session{
		ID: "s3", ParentID: "s1", Project: "shop", Kind: usage.SubagentSessionKind,
		Agent: "CodeScout", StartedAt: *nov2At("10:00:01.000"),
	}
	scoutTotals := usage.SessionTotals{
		Session: scout, Requests: 1, TotalTokens: 3150, Cost: 4_050_000, CostIncludingSubagents: 4_050_000,
	}

	cases := []struct {
		name   string
		period usage.Period
		want   []usage.SessionTotals
	}{
		{
			name:   "the scout's work contributes only to the parent's cost including subagents",
			period: usage.Period{From: nov2At("10:01:20.000")},
			want: []usage.SessionTotals{
				{Session: shop, Requests: 2, TotalTokens: 5270, Cost: 8_012_500, CostIncludingSubagents: 12_062_500},
				scoutTotals,
			},
		},
		{
			name:   "the scout keeps its parent ID when only the scout was active",
			period: usage.Period{From: nov2At("10:02:05.000"), To: nov2At("10:02:10.000")},
			want:   []usage.SessionTotals{scoutTotals},
		},
		{
			name:   "a compaction alone does not give the parent a row",
			period: usage.Period{From: nov2At("10:02:20.000")},
			want:   []usage.SessionTotals{},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := omp.Report(sessions, tc.period)
			assert.NoError(t, err)
			assert.Equal(t, tc.want, got.Sessions)
		})
	}
}
