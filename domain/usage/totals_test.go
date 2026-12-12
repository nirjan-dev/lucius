package usage_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/usage"
)

func TestUsageTotals(t *testing.T) {
	cases := []struct {
		Name     string
		Requests usage.Requests
		Want     []usage.ModelTotals
	}{
		{
			Name:     "no requests give empty totals",
			Requests: []usage.Request{},
			Want:     []usage.ModelTotals{},
		},
		{
			// prompt 1100, hit rate 50/1100 = 4.545…% → 455 (454 if rounded down)
			Name: "one request gives one row",
			Requests: []usage.Request{
				{Model: "acme/large-1", Input: 1000, Output: 1000, CacheRead: 50, CacheWrite: 50, Cost: 10_000_000},
			},
			Want: []usage.ModelTotals{
				{
					Model: "acme/large-1", Requests: 1,
					Input: 1000, Output: 1000, CacheRead: 50, CacheWrite: 50, TotalTokens: 2100,
					Cost: 10_000_000, CacheHitRate: 455,
				},
			},
		},
		{
			// prompt 1650, hit rate 70/1650 = 4.242…% → 424
			Name: "same model twice is summed",
			Requests: []usage.Request{
				{Model: "acme/large-1", Input: 1000, Output: 1000, CacheRead: 50, CacheWrite: 50, Cost: 10_000_000},
				{Model: "acme/large-1", Input: 500, Output: 500, CacheRead: 20, CacheWrite: 30, Cost: 5_000_000},
			},
			Want: []usage.ModelTotals{
				{
					Model: "acme/large-1", Requests: 2,
					Input: 1500, Output: 1500, CacheRead: 70, CacheWrite: 80, TotalTokens: 3150,
					Cost: 15_000_000, CacheHitRate: 424,
				},
			},
		},
		{
			// large-1 costs more but has fewer tokens, so cost must decide.
			// medium-1: prompt 2670, hit rate 110/2670 = 4.119…% → 412
			Name: "higher cost comes first, even with fewer tokens",
			Requests: []usage.Request{
				{Model: "acme/medium-1", Input: 1500, Output: 500, CacheRead: 20, CacheWrite: 30, Cost: 3_000_000},
				{Model: "acme/large-1", Input: 1000, Output: 1000, CacheRead: 50, CacheWrite: 50, Cost: 20_000_000},
				{Model: "acme/medium-1", Input: 1000, Output: 500, CacheRead: 90, CacheWrite: 30, Cost: 3_000_000},
			},
			Want: []usage.ModelTotals{
				{
					Model: "acme/large-1", Requests: 1,
					Input: 1000, Output: 1000, CacheRead: 50, CacheWrite: 50, TotalTokens: 2100,
					Cost: 20_000_000, CacheHitRate: 455,
				},
				{
					Model: "acme/medium-1", Requests: 2,
					Input: 2500, Output: 1000, CacheRead: 110, CacheWrite: 60, TotalTokens: 3670,
					Cost: 6_000_000, CacheHitRate: 412,
				},
			},
		},
		{
			// medium-1 sorts after large-1 by name, so only total tokens put it first.
			Name: "equal cost: more total tokens come first",
			Requests: []usage.Request{
				{Model: "acme/large-1", Input: 1000, Output: 1000, CacheRead: 50, CacheWrite: 50, Cost: 5_000_000},
				{Model: "acme/medium-1", Input: 2500, Output: 1000, CacheRead: 110, CacheWrite: 60, Cost: 5_000_000},
			},
			Want: []usage.ModelTotals{
				{
					Model: "acme/medium-1", Requests: 1,
					Input: 2500, Output: 1000, CacheRead: 110, CacheWrite: 60, TotalTokens: 3670,
					Cost: 5_000_000, CacheHitRate: 412,
				},
				{
					Model: "acme/large-1", Requests: 1,
					Input: 1000, Output: 1000, CacheRead: 50, CacheWrite: 50, TotalTokens: 2100,
					Cost: 5_000_000, CacheHitRate: 455,
				},
			},
		},
		{
			Name: "equal cost and tokens: ordered by model name",
			Requests: []usage.Request{
				{Model: "acme/medium-1", Input: 1000, Output: 1000, CacheRead: 50, CacheWrite: 50, Cost: 5_000_000},
				{Model: "acme/large-1", Input: 1000, Output: 1000, CacheRead: 50, CacheWrite: 50, Cost: 5_000_000},
			},
			Want: []usage.ModelTotals{
				{
					Model: "acme/large-1", Requests: 1,
					Input: 1000, Output: 1000, CacheRead: 50, CacheWrite: 50, TotalTokens: 2100,
					Cost: 5_000_000, CacheHitRate: 455,
				},
				{
					Model: "acme/medium-1", Requests: 1,
					Input: 1000, Output: 1000, CacheRead: 50, CacheWrite: 50, TotalTokens: 2100,
					Cost: 5_000_000, CacheHitRate: 455,
				},
			},
		},
		{
			// 5500/22600 = 24.336…% → 2434; rounding down would give 2433.
			Name: "cache hit rate rounds to the nearest basis point",
			Requests: []usage.Request{
				{Model: "acme/medium-1", Input: 17100, CacheRead: 5500},
			},
			Want: []usage.ModelTotals{
				{
					Model: "acme/medium-1", Requests: 1,
					Input: 17100, CacheRead: 5500, TotalTokens: 22600,
					CacheHitRate: 2434,
				},
			},
		},
		{
			Name: "no prompt tokens give a zero cache hit rate",
			Requests: []usage.Request{
				{Model: "acme/small-1", Output: 100},
			},
			Want: []usage.ModelTotals{
				{Model: "acme/small-1", Requests: 1, Output: 100, TotalTokens: 100},
			},
		},
	}

	for _, test := range cases {
		t.Run(test.Name, func(t *testing.T) {
			got, err := usage.Totals(test.Requests)
			assert.NoError(t, err)
			assert.Equal(t, test.Want, got)
		})
	}
}
