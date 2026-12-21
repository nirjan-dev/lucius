package usage_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/usage"
)

func TestHarnessCallsOf(t *testing.T) {
	// Both purposes are features. The ordinary request has no purpose and
	// must not contribute, even though it costs more than all three calls.
	categoryOf := func(string) usage.HarnessCallCategory { return usage.FeatureCategory }
	requests := []usage.Request{
		{Purpose: "title", Input: 100, CacheRead: 200, CacheWrite: 50, Output: 20, Cost: 700_000},
		{Input: 9000, Output: 500, Cost: 50_000_000},
		{Purpose: "recap", Input: 800, Output: 100, Cost: 1_000_000},
		{Purpose: "title", Input: 150, Output: 10, Cost: 600_000},
	}

	// Together the titles cost more than the recap despite fewer prompt tokens.
	want := []usage.HarnessCallTotals{
		{
			Category: usage.FeatureCategory, Requests: 3, PromptTokens: 1300, Cost: 2_300_000,
			Purposes: []usage.PurposeTotals{
				{Purpose: "title", Requests: 2, PromptTokens: 500, Cost: 1_300_000},
				{Purpose: "recap", Requests: 1, PromptTokens: 800, Cost: 1_000_000},
			},
		},
	}
	assert.Equal(t, want, usage.HarnessCallsOf(requests, categoryOf))
}

func TestHarnessCallsOfMultipleCategories(t *testing.T) {
	categories := map[string]usage.HarnessCallCategory{
		"title":             usage.FeatureCategory,
		"find":              usage.ToolCategory,
		"web-search":        usage.ToolCategory,
		"compaction:remote": usage.MaintenanceCategory,
		"new-purpose":       usage.UnknownCategory,
	}
	categoryOf := func(purpose string) usage.HarnessCallCategory { return categories[purpose] }
	requests := []usage.Request{
		{Purpose: "title", Input: 1000, Cost: 900_000},
		{Purpose: "find", Input: 100, Cost: 400_000},
		{Purpose: "new-purpose", Input: 4000, Cost: 200_000},
		{Purpose: "compaction:remote", Input: 2000, Cost: 800_000},
		{Purpose: "web-search", Input: 200, Cost: 700_000},
	}

	// Neither tool costs as much as the title, but together they cost more.
	want := []usage.HarnessCallTotals{
		{
			Category: usage.ToolCategory, Requests: 2, PromptTokens: 300, Cost: 1_100_000,
			Purposes: []usage.PurposeTotals{
				{Purpose: "web-search", Requests: 1, PromptTokens: 200, Cost: 700_000},
				{Purpose: "find", Requests: 1, PromptTokens: 100, Cost: 400_000},
			},
		},
		{
			Category: usage.FeatureCategory, Requests: 1, PromptTokens: 1000, Cost: 900_000,
			Purposes: []usage.PurposeTotals{
				{Purpose: "title", Requests: 1, PromptTokens: 1000, Cost: 900_000},
			},
		},
		{
			Category: usage.MaintenanceCategory, Requests: 1, PromptTokens: 2000, Cost: 800_000,
			Purposes: []usage.PurposeTotals{
				{Purpose: "compaction:remote", Requests: 1, PromptTokens: 2000, Cost: 800_000},
			},
		},
		{
			Category: usage.UnknownCategory, Requests: 1, PromptTokens: 4000, Cost: 200_000,
			Purposes: []usage.PurposeTotals{
				{Purpose: "new-purpose", Requests: 1, PromptTokens: 4000, Cost: 200_000},
			},
		},
	}
	assert.Equal(t, want, usage.HarnessCallsOf(requests, categoryOf))
}

func TestHarnessCallsOfBreaksCostTiesByPromptTokensThenName(t *testing.T) {
	categories := map[string]usage.HarnessCallCategory{
		"recap":             usage.FeatureCategory,
		"title":             usage.FeatureCategory,
		"auto-thinking":     usage.FeatureCategory,
		"compaction:remote": usage.MaintenanceCategory,
		"find":              usage.ToolCategory,
	}
	categoryOf := func(purpose string) usage.HarnessCallCategory { return categories[purpose] }
	requests := []usage.Request{
		{Purpose: "compaction:remote", Input: 500, Cost: 300_000},
		{Purpose: "recap", Input: 100, Cost: 100_000},
		{Purpose: "auto-thinking", Input: 100, Cost: 100_000},
		{Purpose: "title", Input: 300, Cost: 100_000},
		{Purpose: "find", Input: 700, Cost: 300_000},
	}

	var categoryOrder []usage.HarnessCallCategory
	var featureOrder []string
	for _, c := range usage.HarnessCallsOf(requests, categoryOf) {
		categoryOrder = append(categoryOrder, c.Category)
		if c.Category == usage.FeatureCategory {
			for _, p := range c.Purposes {
				featureOrder = append(featureOrder, p.Purpose)
			}
		}
	}

	// All categories cost the same: tool has 700 prompt tokens, the others 500.
	assert.Equal(t, []usage.HarnessCallCategory{usage.ToolCategory, usage.FeatureCategory, usage.MaintenanceCategory}, categoryOrder)
	// All features cost the same: title has 300 prompt tokens, the others 100.
	assert.Equal(t, []string{"title", "auto-thinking", "recap"}, featureOrder)
}
