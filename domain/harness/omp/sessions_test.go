package omp_test

import (
	"testing"
	"testing/fstest"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/harness/omp"
	"github.com/nirjan-dev/lucius/domain/usage"
)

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
	scoutTotals := usage.SessionTotals{Session: scout, Requests: 1, TotalTokens: 3150, Cost: 4_050_000}

	cases := []struct {
		name   string
		period usage.Period
		want   []usage.SessionTotals
	}{
		{
			name:   "the parent counts its second reply and title but not the scout's work",
			period: usage.Period{From: nov2At("10:01:20.000")},
			want: []usage.SessionTotals{
				{Session: shop, Requests: 2, TotalTokens: 5270, Cost: 8_012_500},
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
