package omp_test

import (
	"testing"
	"testing/fstest"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/harness/omp"
	"github.com/nirjan-dev/lucius/domain/usage"
)

func TestReportHarnessCalls(t *testing.T) {
	cases := []struct {
		purpose  string
		category usage.HarnessCallCategory
	}{
		{"composer-prediction", usage.FeatureCategory},
		{"recap", usage.FeatureCategory},
		{"task-completion-probe", usage.FeatureCategory},
		{"title", usage.FeatureCategory},
		{"title-fork", usage.FeatureCategory},
		{"job-widget", usage.FeatureCategory},
		{"job-caption", usage.FeatureCategory},
		{"task-label", usage.FeatureCategory},
		{"auto-thinking", usage.FeatureCategory},
		{"web-search", usage.ToolCategory},
		{"find", usage.ToolCategory},
		{"compaction:remote", usage.MaintenanceCategory},
		{"compaction:new-method", usage.MaintenanceCategory},
		{"compaction:", usage.UnknownCategory},
		{"compaction", usage.UnknownCategory},
		{"recompaction:remote", usage.UnknownCategory},
		{"Title", usage.UnknownCategory},
		{"new-purpose", usage.UnknownCategory},
	}
	for _, tc := range cases {
		t.Run(tc.purpose, func(t *testing.T) {
			assertHarnessCall(t, harnessCallWithPurpose(tc.purpose), tc.category, tc.purpose)
		})
	}

	t.Run("missing purpose", func(t *testing.T) {
		assertHarnessCall(t, harnessCallWithoutPurpose, usage.UnknownCategory, "(missing)")
	})
	t.Run("empty purpose", func(t *testing.T) {
		assertHarnessCall(t, harnessCallWithPurpose(""), usage.UnknownCategory, "(missing)")
	})
}

func assertHarnessCall(t *testing.T, line string, category usage.HarnessCallCategory, purpose string) {
	t.Helper()
	sessions := fstest.MapFS{mainSessionPath: file(header1, line)}
	got, err := omp.Report(sessions, usage.Period{})
	assert.NoError(t, err)
	want := []usage.HarnessCallTotals{
		{
			Category: category, Requests: 1, PromptTokens: 600, Cost: 700_000,
			Purposes: []usage.PurposeTotals{
				{Purpose: purpose, Requests: 1, PromptTokens: 600, Cost: 700_000},
			},
		},
	}
	assert.Equal(t, want, got.HarnessCalls)
}
