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

func TestReportSessionGroupsExcludeStartsBeforeThePeriod(t *testing.T) {
	sessions := fstest.MapFS{
		mainSessionPath:              file(header1, assistantLarge1, assistantLarge2),
		sessionDir + "Explore.jsonl": file(taskHeader, initScout, assistantMedium1, harnessCallSmall1),
	}
	got, err := omp.Report(sessions, usage.Period{From: nov2At("10:01:20.000")})
	assert.NoError(t, err)

	// Both sessions were active in shop, but only the scout started work in the period.
	want := usage.SessionGroups{
		ByKind: []usage.SessionGroupTotals{
			{Name: "main", Sessions: 1, Requests: 1, Cost: 7_312_500},
			{
				Name: "subagent", Sessions: 1, Requests: 2, Cost: 4_750_000,
				StartupSessions: 1, StartupPromptTokens: 3000, MeanStartupPromptTokens: new(3000.0),
			},
		},
		ByAgent: []usage.SessionGroupTotals{
			{
				Name: "CodeScout", Sessions: 1, Requests: 2, Cost: 4_750_000,
				StartupSessions: 1, StartupPromptTokens: 3000, MeanStartupPromptTokens: new(3000.0),
			},
		},
		ByProject: []usage.SessionGroupTotals{
			{
				Name: "shop", Sessions: 2, Requests: 3, Cost: 12_062_500,
				StartupSessions: 1, StartupPromptTokens: 3000, MeanStartupPromptTokens: new(3000.0),
			},
		},
	}
	assert.Equal(t, want, got.SessionGroups)
}

func TestReportProjectInstructions(t *testing.T) {
	sessions := fstest.MapFS{
		mainSessionPath: file(header1,
			userAt, assistantLarge1WithSnapshot, assistantLarge2WithSnapshot,
			userAt, assistantLarge1Aborted, assistantMedium1NoToolSchemas),
		sessionDir + "Explore.jsonl": file(blogTaskHeader, initScout,
			userAt, withEntryID(assistantLarge2WithSnapshot, "t1"), resultAt, withEntryID(assistantMedium1NoToolSchemas, "t2")),
	}

	t.Run("a delegated prompt is measured in its own project when its first reply finishes", func(t *testing.T) {
		got, err := omp.Report(sessions, usage.Period{From: nov2At("10:01:20.000")})
		assert.NoError(t, err)
		// Shop's first prompt already had a reply. Its second was aborted.
		// Neither may borrow a later estimate. Blog uses 3500 - 2200, not 2500.
		want := []usage.SessionGroupTotals{
			{Name: "shop", Sessions: 1, Requests: 3, Cost: 12_862_500},
			{
				Name: "blog", Sessions: 1, Requests: 2, Cost: 11_362_500,
				StartupSessions: 1, StartupPromptTokens: 4550, MeanStartupPromptTokens: new(4550.0),
				InstructionSamples: 1, MeanInstructionTokens: new(1300.0),
			},
		}
		assert.Equal(t, want, got.SessionGroups.ByProject)
	})

	t.Run("a prompt alone before the end contributes no measurement", func(t *testing.T) {
		got, err := omp.Report(sessions, usage.Period{To: nov2At("10:01:20.000")})
		assert.NoError(t, err)
		want := []usage.SessionGroupTotals{
			{
				Name: "shop", Sessions: 1, Requests: 1, Cost: 14_000_000,
				StartupSessions: 1, StartupPromptTokens: 4400, MeanStartupPromptTokens: new(4400.0),
				InstructionSamples: 1, MeanInstructionTokens: new(1320.0),
			},
		}
		assert.Equal(t, want, got.SessionGroups.ByProject)
	})
}

func TestReportCountsCopiedSubagentOnce(t *testing.T) {
	// The reviewer names the second copy, not the one discovered first.
	scout := func() *fstest.MapFile {
		return file(title, taskHeader, initScout, assistantLarge1, harnessCallSmall1, compaction1)
	}
	sessions := fstest.MapFS{
		mainSessionPath:        file(header1, assistantLarge2),
		"backup/Explore.jsonl": scout(),
		"work/Explore.jsonl":   scout(),
		"work/Review.jsonl":    file(taskWithParent("s4", "/sessions/work/Explore.jsonl"), initReviewer, assistantMedium1),
	}

	got, err := omp.Report(sessions, usage.Period{})
	assert.NoError(t, err)
	want := []usage.SessionTotals{
		{
			Session: usage.Session{
				ID: "s3", ParentID: "s1", Kind: usage.SubagentSessionKind, Agent: "CodeScout",
				Project: "shop", StartedAt: *nov2At("10:00:01.000"),
			},
			Requests: 2, TotalTokens: 5220, Cost: 14_700_000, CostIncludingSubagents: 18_750_000,
			StartupPromptTokens: new(int64(4400)), PeakPromptTokens: new(int64(4400)),
		},
		{
			Session:  usage.Session{ID: "s1", Kind: usage.MainSessionKind, Project: "shop", StartedAt: *nov2At("10:00:00.000")},
			Requests: 1, TotalTokens: 4650, Cost: 7_312_500, CostIncludingSubagents: 26_062_500,
			StartupPromptTokens: new(int64(4550)), PeakPromptTokens: new(int64(4550)),
		},
		{
			Session: usage.Session{
				ID: "s4", ParentID: "s3", Kind: usage.SubagentSessionKind, Agent: "reviewer",
				Project: "shop", StartedAt: *nov2At("10:00:05.000"),
			},
			Requests: 1, TotalTokens: 3150, Cost: 4_050_000, CostIncludingSubagents: 4_050_000,
			StartupPromptTokens: new(int64(3000)), PeakPromptTokens: new(int64(3000)),
		},
	}
	assert.Equal(t, want, got.Sessions)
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
			{
				Session: scout, Requests: 1, TotalTokens: 4600, Cost: 14_000_000, CostIncludingSubagents: 18_750_000,
				StartupPromptTokens: new(int64(4400)), PeakPromptTokens: new(int64(4400)),
			},
			{
				Session: shop, Requests: 1, TotalTokens: 4650, Cost: 7_312_500, CostIncludingSubagents: 26_062_500,
				StartupPromptTokens: new(int64(4550)), PeakPromptTokens: new(int64(4550)),
			},
			{
				Session: reviewer, Requests: 2, TotalTokens: 3770, Cost: 4_750_000, CostIncludingSubagents: 4_750_000,
				StartupPromptTokens: new(int64(3000)), PeakPromptTokens: new(int64(3000)),
			},
		}
		assert.Equal(t, want, got.Sessions)
	})

	t.Run("the reviewer's reply reaches shop through the inactive scout", func(t *testing.T) {
		// Start at shop's reply, after the scout's. End just as the title finishes.
		period := usage.Period{From: nov2At("10:01:20.000"), To: nov2At("10:02:10.000")}
		got, err := omp.Report(sessions, period)
		assert.NoError(t, err)
		want := []usage.SessionTotals{
			{
				Session: shop, Requests: 1, TotalTokens: 4650, Cost: 7_312_500, CostIncludingSubagents: 11_362_500,
				StartupPromptTokens: new(int64(4550)), PeakPromptTokens: new(int64(4550)),
			},
			{
				Session: reviewer, Requests: 1, TotalTokens: 3150, Cost: 4_050_000, CostIncludingSubagents: 4_050_000,
				StartupPromptTokens: new(int64(3000)), PeakPromptTokens: new(int64(3000)),
			},
		}
		assert.Equal(t, want, got.Sessions)
	})
}

func TestReportMessagesGrowthPerRequest(t *testing.T) {
	// In clock order the three compositions have 880, 1050 and 500 Messages tokens.
	cases := []struct {
		name    string
		session *fstest.MapFile
		period  usage.Period
		want    *float64
	}{
		{
			name:    "file order wins over timestamps and a title does not interrupt the pair",
			session: file(header1, assistantMedium1NoToolSchemas, harnessCallSmall1, assistantLarge1WithSnapshot),
			want:    new(380.0),
		},
		{
			name:    "an earlier reply is not a baseline for the first visible request",
			session: file(header1, assistantLarge1WithSnapshot, assistantLarge2WithSnapshot, assistantMedium1NoToolSchemas),
			period:  usage.Period{From: nov2At("10:01:20.000"), To: nov2At("10:02:10.000")},
			want:    new(-550.0),
		},
		{
			name:    "a reply exactly at the end cannot complete a pair",
			session: file(header1, assistantLarge1WithSnapshot, assistantLarge2WithSnapshot, assistantMedium1NoToolSchemas),
			period:  usage.Period{From: nov2At("10:00:30.000"), To: nov2At("10:02:05.000")},
			want:    new(170.0),
		},
		{
			name:    "an excluded reply between visible replies breaks the pair",
			session: file(header1, assistantLarge2WithSnapshot, assistantLarge1WithSnapshot, assistantMedium1NoToolSchemas),
			period:  usage.Period{From: nov2At("10:01:20.000")},
		},
		{
			name:    "a compaction breaks the pair even when both snapshots have the same epoch",
			session: file(header1, assistantLarge1WithSnapshot, compaction1, assistantMedium1NoToolSchemas),
		},
		{
			name:    "a reply without a composition breaks the pair",
			session: file(header1, assistantLarge1WithSnapshot, assistantLarge1Aborted, assistantMedium1NoToolSchemas),
		},
		{
			name:    "a new pair can start after a compaction",
			session: file(header1, assistantLarge1WithSnapshot, compaction1, assistantLarge2WithSnapshot, assistantMedium1NoToolSchemas),
			want:    new(-550.0),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := omp.Report(fstest.MapFS{mainSessionPath: tc.session}, tc.period)
			assert.NoError(t, err)
			assert.Equal(t, tc.want, got.Sessions[0].MessagesGrowthPerRequest)
		})
	}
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
		StartupPromptTokens: new(int64(3000)), PeakPromptTokens: new(int64(3000)),
	}

	cases := []struct {
		name   string
		period usage.Period
		want   []usage.SessionTotals
	}{
		{
			name:   "a later peak does not change the first prompt",
			period: usage.Period{To: nov2At("10:02:05.000")},
			want: []usage.SessionTotals{
				{
					Session: shop, Requests: 2, TotalTokens: 9250, Cost: 21_312_500, CostIncludingSubagents: 21_312_500,
					StartupPromptTokens: new(int64(4400)), PeakPromptTokens: new(int64(4550)),
				},
			},
		},
		{
			name:   "the scout's work contributes only to the parent's cost including subagents",
			period: usage.Period{From: nov2At("10:01:20.000")},
			want: []usage.SessionTotals{
				{
					Session: shop, Requests: 2, TotalTokens: 5270, Cost: 8_012_500, CostIncludingSubagents: 12_062_500,
					PeakPromptTokens: new(int64(4550)), // start-up predates the period
				},
				scoutTotals,
			},
		},
		{
			name:   "the scout keeps its parent ID when only the scout was active",
			period: usage.Period{From: nov2At("10:02:05.000"), To: nov2At("10:02:10.000")},
			want:   []usage.SessionTotals{scoutTotals},
		},
		{
			name:   "a title alone gives the parent a row but neither prompt measurement",
			period: usage.Period{From: nov2At("10:02:10.000")},
			want: []usage.SessionTotals{
				{Session: shop, Requests: 1, TotalTokens: 620, Cost: 700_000, CostIncludingSubagents: 700_000},
			},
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
