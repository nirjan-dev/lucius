package usage_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/usage"
)

func TestContextOf(t *testing.T) {
	cases := []struct {
		Name        string
		Requests    []usage.Request
		Compactions []usage.Compaction
		Want        usage.ContextTotals
	}{
		{
			// The request's prompt is 100 + 800 + 100 = 1000, so Messages is
			// 1000 - 500 - 300 = 200; with the harness call, 1100 prompt tokens.
			// Exact shares: 4545.45, 2727.27, 1818.18 and 909.09. Rounding each
			// to the nearest gives 4545 + 2727 + 1818 + 909 = 9999. Largest
			// remainder rounds all down to the same 9999, then gives the leftover
			// basis point to the largest remainder: tool definitions (.45).
			Name: "a request with a composition is split into parts, and a harness call is its own category",
			Requests: []usage.Request{
				{
					Model: "acme/large-1", Input: 100, CacheRead: 800, CacheWrite: 100,
					Composition: &usage.Composition{ToolDefinitions: 500, Instructions: 300},
				},
				{Model: "acme/small-1", Input: 100, Purpose: "title"},
			},
			Want: usage.ContextTotals{
				ToolDefinitions: usage.ContextPart{Tokens: 500, Share: 4546, Requests: 1},
				Instructions:    usage.ContextPart{Tokens: 300, Share: 2727, Requests: 1},
				Messages:        usage.ContextPart{Tokens: 200, Share: 1818, Requests: 1},
				HarnessCalls:    usage.ContextPart{Tokens: 100, Share: 909, Requests: 1},
				PromptTokens:    1100,
			},
		},
		{
			Name: "no requests give no tokens and no shares",
			Want: usage.ContextTotals{},
		},
		{
			// Shares come from the totals: tool definitions are 1000 of 4000
			// tokens, 25%. Averaging each request's share would give
			// (50% + 16.7%) / 2 = 33.3% instead.
			Name: "requests with a composition are summed before shares are worked out",
			Requests: []usage.Request{
				{
					Model: "acme/large-1", Input: 200, CacheRead: 700, CacheWrite: 100,
					Composition: &usage.Composition{ToolDefinitions: 500, Instructions: 300},
				},
				{
					Model: "acme/large-1", Input: 300, CacheRead: 2500, CacheWrite: 200,
					Composition: &usage.Composition{ToolDefinitions: 500, Instructions: 300},
				},
			},
			Want: usage.ContextTotals{
				ToolDefinitions: usage.ContextPart{Tokens: 1000, Share: 2500, Requests: 2},
				Instructions:    usage.ContextPart{Tokens: 600, Share: 1500, Requests: 2},
				Messages:        usage.ContextPart{Tokens: 2400, Share: 6000, Requests: 2},
				PromptTokens:    4000,
			},
		},
		{
			// A harness call's prompt is input + cache read + cache write, like
			// any request's: 50 + 400 + 50 = 500 of 2000 prompt tokens.
			Name: "a harness call counts its cached prompt tokens too",
			Requests: []usage.Request{
				{
					Model: "acme/large-1", Input: 300, CacheRead: 1100, CacheWrite: 100,
					Composition: &usage.Composition{ToolDefinitions: 600, Instructions: 300},
				},
				{Model: "acme/small-1", Input: 50, CacheRead: 400, CacheWrite: 50, Purpose: "composer-prediction"},
			},
			Want: usage.ContextTotals{
				ToolDefinitions: usage.ContextPart{Tokens: 600, Share: 3000, Requests: 1},
				Instructions:    usage.ContextPart{Tokens: 300, Share: 1500, Requests: 1},
				Messages:        usage.ContextPart{Tokens: 600, Share: 3000, Requests: 1},
				HarnessCalls:    usage.ContextPart{Tokens: 500, Share: 2500, Requests: 1},
				PromptTokens:    2000,
			},
		},
		{
			// Exact shares are 3333.33 each, so one basis point is left over
			// and all three remainders tie; it goes to the first category.
			Name: "a tie for the leftover basis point goes to the earlier category",
			Requests: []usage.Request{
				{
					Model: "acme/large-1", Input: 300,
					Composition: &usage.Composition{ToolDefinitions: 100, Instructions: 100},
				},
			},
			Want: usage.ContextTotals{
				ToolDefinitions: usage.ContextPart{Tokens: 100, Share: 3334, Requests: 1},
				Instructions:    usage.ContextPart{Tokens: 100, Share: 3333, Requests: 1},
				Messages:        usage.ContextPart{Tokens: 100, Share: 3333, Requests: 1},
				PromptTokens:    300,
			},
		},
		{
			// Compactions are not requests: they add no prompt tokens.
			Name: "compactions are counted, with their tokens before and after summed",
			Compactions: []usage.Compaction{
				{TokensBefore: 7400, TokensAfter: 6550},
				{TokensBefore: 12000, TokensAfter: 3000},
			},
			Want: usage.ContextTotals{
				Compactions: usage.CompactionTotals{Count: 2, TokensBefore: 19400, TokensAfter: 9550},
			},
		},
		{
			// An aborted request has no composition and isn't a harness call.
			// Its 200 prompt tokens are Unknown: 200 of 1000.
			// Last on purpose: until Unknown is handled this case panics, and
			// a panic stops the cases after it.
			Name: "a request without a composition that isn't a harness call is Unknown",
			Requests: []usage.Request{
				{
					Model: "acme/large-1", Input: 100, CacheRead: 600, CacheWrite: 100,
					Composition: &usage.Composition{ToolDefinitions: 400, Instructions: 200},
				},
				{Model: "acme/large-1", Input: 200},
			},
			Want: usage.ContextTotals{
				ToolDefinitions: usage.ContextPart{Tokens: 400, Share: 4000, Requests: 1},
				Instructions:    usage.ContextPart{Tokens: 200, Share: 2000, Requests: 1},
				Messages:        usage.ContextPart{Tokens: 200, Share: 2000, Requests: 1},
				Unknown:         usage.ContextPart{Tokens: 200, Share: 2000, Requests: 1},
				PromptTokens:    1000,
			},
		},
		{
			// "Above" is strict: 100,000 is not above 100k, and 200,000 is above
			// 100k but not above 200k. 200,000 of 300,000 is 66.67%.
			Name: "a prompt exactly at a band's limit is not above it",
			Requests: []usage.Request{
				{Model: "acme/large-1", Input: 100_000, Cost: 300_000_000},
				{Model: "acme/large-1", Input: 200_000, Cost: 600_000_000},
			},
			Want: usage.ContextTotals{
				Unknown:      usage.ContextPart{Tokens: 300_000, Share: 10000, Requests: 2},
				PromptTokens: 300_000,
				Above100k:    usage.SizeBand{Requests: 1, PromptTokens: 200_000, Share: 6667, Cost: 600_000_000},
			},
		},
		{
			Name: "a request above 100k but not 200k is only in the first band",
			Requests: []usage.Request{
				{Model: "acme/large-1", Input: 150_000, Cost: 500_000_000},
				{Model: "acme/large-1", Input: 50_000, Cost: 100_000_000},
			},
			Want: usage.ContextTotals{
				Unknown:      usage.ContextPart{Tokens: 200_000, Share: 10000, Requests: 2},
				PromptTokens: 200_000,
				Above100k:    usage.SizeBand{Requests: 1, PromptTokens: 150_000, Share: 7500, Cost: 500_000_000},
			},
		},
		{
			// 250,000 of 300,000 is 83.33%, rounded to the nearest basis point.
			Name: "a request above 200k is in both bands",
			Requests: []usage.Request{
				{Model: "acme/large-1", Input: 250_000, Cost: 800_000_000},
				{Model: "acme/large-1", Input: 50_000, Cost: 100_000_000},
			},
			Want: usage.ContextTotals{
				Unknown:      usage.ContextPart{Tokens: 300_000, Share: 10000, Requests: 2},
				PromptTokens: 300_000,
				Above100k:    usage.SizeBand{Requests: 1, PromptTokens: 250_000, Share: 8333, Cost: 800_000_000},
				Above200k:    usage.SizeBand{Requests: 1, PromptTokens: 250_000, Share: 8333, Cost: 800_000_000},
			},
		},
		{
			// Its prompt is 10,000 + 140,000 cached: the bands look at the whole
			// prompt, whatever category the request lands in.
			Name: "a harness call above 100k counts in the band",
			Requests: []usage.Request{
				{Model: "acme/small-1", Input: 10_000, CacheRead: 140_000, Cost: 200_000_000, Purpose: "composer-prediction"},
			},
			Want: usage.ContextTotals{
				HarnessCalls: usage.ContextPart{Tokens: 150_000, Share: 10000, Requests: 1},
				PromptTokens: 150_000,
				Above100k:    usage.SizeBand{Requests: 1, PromptTokens: 150_000, Share: 10000, Cost: 200_000_000},
			},
		},
		{
			// The first request's estimates (600 + 500) exceed its 1000-token
			// prompt, so its Messages is -100; the second's is 1900. Messages
			// overall is 1800 of 4000, so the shares are worked out as usual.
			Name: "an overestimated request is counted, and its negative Messages is kept",
			Requests: []usage.Request{
				{
					Model: "acme/large-1", Input: 100, CacheRead: 900,
					Composition: &usage.Composition{ToolDefinitions: 600, Instructions: 500},
				},
				{
					Model: "acme/large-1", Input: 300, CacheRead: 2700,
					Composition: &usage.Composition{ToolDefinitions: 600, Instructions: 500},
				},
			},
			Want: usage.ContextTotals{
				ToolDefinitions:       usage.ContextPart{Tokens: 1200, Share: 3000, Requests: 2},
				Instructions:          usage.ContextPart{Tokens: 1000, Share: 2500, Requests: 2},
				Messages:              usage.ContextPart{Tokens: 1800, Share: 4500, Requests: 2},
				PromptTokens:          4000,
				RequestsOverestimated: 1,
			},
		},
		{
			// Messages overall is -100. Its tokens stay negative, but its share
			// is worked out as 0, so tool definitions and instructions share
			// the 10000: 600 and 500 of 1100 are 5454.55 and 4545.45.
			Name: "a negative Messages total gets share 0",
			Requests: []usage.Request{
				{
					Model: "acme/large-1", Input: 100, CacheRead: 900,
					Composition: &usage.Composition{ToolDefinitions: 600, Instructions: 500},
				},
			},
			Want: usage.ContextTotals{
				ToolDefinitions:       usage.ContextPart{Tokens: 600, Share: 5455, Requests: 1},
				Instructions:          usage.ContextPart{Tokens: 500, Share: 4545, Requests: 1},
				Messages:              usage.ContextPart{Tokens: -100, Share: 0, Requests: 1},
				PromptTokens:          1000,
				RequestsOverestimated: 1,
			},
		},
		{
			// Estimates of exactly the prompt leave Messages at 0: not negative,
			// so not overestimated.
			Name: "estimates equal to the prompt are not overestimated",
			Requests: []usage.Request{
				{
					Model: "acme/large-1", Input: 100, CacheRead: 1000,
					Composition: &usage.Composition{ToolDefinitions: 600, Instructions: 500},
				},
			},
			Want: usage.ContextTotals{
				ToolDefinitions: usage.ContextPart{Tokens: 600, Share: 5455, Requests: 1},
				Instructions:    usage.ContextPart{Tokens: 500, Share: 4545, Requests: 1},
				Messages:        usage.ContextPart{Tokens: 0, Share: 0, Requests: 1},
				PromptTokens:    1100,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			got := usage.ContextOf(tc.Requests, tc.Compactions)
			assert.Equal(t, tc.Want, got)
		})
	}
}
