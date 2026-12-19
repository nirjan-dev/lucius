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
	}
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			got := usage.ContextOf(tc.Requests, tc.Compactions)
			assert.Equal(t, tc.Want, got)
		})
	}
}
