package usage_test

import (
	"reflect"
	"testing"

	"github.com/alecthomas/assert/v2"
	"pgregory.net/rapid"

	"github.com/nirjan-dev/lucius/domain/usage"
)

func TestReasoningOf(t *testing.T) {
	// One model handles both harness calls and assistant requests without
	// a recorded level. Zero-cost requests still contribute to the mean.
	got := usage.ReasoningOf([]usage.Request{
		{Model: "b", Effort: "low", Cost: 7},
		{Model: "a", Purpose: "title", Cost: 4},
		{Model: "a", Effort: "high", Cost: 11},
		{Model: "a", Effort: "medium", Cost: 5},
		{Model: "a", Cost: 8},
		{Model: "a", Effort: "medium", EndReason: usage.InterruptedReason},
		{Model: "a", Purpose: "recap", Cost: 6},
		{Model: "a", Effort: "off", EndReason: usage.FailedReason},
		{Model: "a", Effort: "high", Cost: 2},
		{Model: "a", Effort: "high"},
	})
	assert.Equal(t, []usage.ReasoningTotals{
		{Model: "a", Effort: "off", Requests: 1},
		{Model: "a", Effort: "medium", Requests: 2, Cost: 5, CostPerRequest: 3},
		{Model: "a", Effort: "high", Requests: 3, Cost: 13, CostPerRequest: 4},
		{Model: "a", Effort: "unknown", Requests: 1, Cost: 8, CostPerRequest: 8},
		{Model: "a", Requests: 2, Cost: 10, CostPerRequest: 5},
		{Model: "b", Effort: "low", Requests: 1, Cost: 7, CostPerRequest: 7},
	}, got)
}

func TestReasoningShareUsesOnlyMeasuredOutput(t *testing.T) {
	// At high effort, 7 of 12 measured output tokens went to reasoning.
	// Averaging individual percentages or including the other 88 tokens
	// would give a different share.
	got := usage.ReasoningOf([]usage.Request{
		{Model: "a", Effort: "high", Output: 3, ReasoningTokens: new(int64(3))},
		{Model: "a", Effort: "high", Output: 88},
		{Model: "a", Effort: "high", Output: 9, ReasoningTokens: new(int64(4))},
		{Model: "a", Effort: "off", Output: 6, ReasoningTokens: new(int64(0))},
		{Model: "a", Effort: "medium", Output: 5},
		{Model: "a", Purpose: "title", Output: 0, ReasoningTokens: new(int64(0))},
	})
	assert.Equal(t, []usage.ReasoningTotals{
		{
			Model: "a", Effort: "off", Requests: 1, MeasuredRequests: 1,
			ReasoningTokens: new(int64(0)), ReasoningShare: new(usage.BasisPoints(0)),
		},
		{Model: "a", Effort: "medium", Requests: 1},
		{
			Model: "a", Effort: "high", Requests: 3, MeasuredRequests: 2,
			ReasoningTokens: new(int64(7)), ReasoningShare: new(usage.BasisPoints(5833)),
		},
		{Model: "a", Requests: 1, MeasuredRequests: 1, ReasoningTokens: new(int64(0))},
	}, got)
}

func TestPropertyReasoningPreservesModelSpendInAnyOrder(t *testing.T) {
	models := rapid.SampledFrom([]string{"a", "b", "c"})
	levels := rapid.SampledFrom([]usage.Effort{"", "off", "low", "high", "max"})
	requests := rapid.SliceOfN(rapid.Custom(func(t *rapid.T) usage.Request {
		r := usage.Request{Model: models.Draw(t, "model"), Cost: usage.NanoUSD(rapid.Int64Range(0, 1_000_000).Draw(t, "cost"))}
		r.Output = rapid.Int64Range(0, 10_000).Draw(t, "output")
		if rapid.Bool().Draw(t, "measured") {
			r.ReasoningTokens = new(rapid.Int64Range(0, r.Output).Draw(t, "reasoning"))
		}
		if rapid.Bool().Draw(t, "harness call") {
			r.Purpose = "title"
		} else {
			r.Effort = levels.Draw(t, "level")
		}
		return r
	}), 0, 40)
	rapid.Check(t, func(t *rapid.T) {
		input := requests.Draw(t, "requests")
		rows := usage.ReasoningOf(input)
		var measured int
		var reasoning int64
		for i := range input {
			if n := input[i].ReasoningTokens; n != nil {
				measured++
				reasoning += *n
			}
		}
		for _, row := range rows {
			measured -= row.MeasuredRequests
			if row.ReasoningTokens != nil {
				reasoning -= *row.ReasoningTokens
			}
		}
		if measured != 0 || reasoning != 0 {
			t.Fatalf("grouping lost %d measurements and %d reasoning tokens", measured, reasoning)
		}
		for _, model := range usage.Totals(input) {
			var count int
			var cost usage.NanoUSD
			for _, row := range rows {
				if row.Model == model.Model {
					count += row.Requests
					cost += row.Cost
				}
			}
			if count != model.Requests || cost != model.Cost {
				t.Fatalf("reasoning rows %+v disagree with model totals %+v", rows, model)
			}
		}
		shuffled := rapid.Permutation(input).Draw(t, "shuffled")
		if got := usage.ReasoningOf(shuffled); !reflect.DeepEqual(rows, got) {
			t.Fatalf("order changed reasoning rows: %+v, shuffled: %+v", rows, got)
		}
	})
}
