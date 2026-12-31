package omp_test

import (
	"fmt"
	"testing"
	"testing/fstest"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/harness/omp"
	"github.com/nirjan-dev/lucius/domain/usage"
)

func TestReportFindingsNameOmpSettings(t *testing.T) {
	cases := []struct{ purpose, setting string }{
		{"composer-prediction", "composer.predictions: false"},
		{"recap", "recap.enabled: false"},
		{"job-widget", "async.widgets: false"},
		{"job-caption", "async.widgets: false"},
		{"title", ""}, // a feature whose setting Lucius doesn't know
	}
	for _, tc := range cases {
		t.Run(tc.purpose, func(t *testing.T) {
			sessions := fstest.MapFS{}
			for i := range 5 {
				header := fmt.Sprintf(`{"type":"session","version":3,"id":"f%d","timestamp":"2026-11-02T10:00:00.000Z","cwd":"/srv/dev/shop"}`, i)
				sessions[fmt.Sprintf("%d.jsonl", i)] = file(header, withEntryID(harnessCallWithPurpose(tc.purpose), fmt.Sprintf("h%d", i)))
			}
			got, err := omp.Report(sessions, usage.Period{})
			assert.NoError(t, err)
			assert.Equal(t, []usage.Finding{usage.CostlyFeatures{Features: []usage.CostlyFeature{{
				PurposeTotals: usage.PurposeTotals{Purpose: tc.purpose, Requests: 5, PromptTokens: 3000, Cost: 3_500_000},
				Share:         10_000, Setting: tc.setting,
			}}}}, got.Findings.Found)
		})
	}
}
