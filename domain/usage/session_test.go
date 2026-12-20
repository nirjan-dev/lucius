package usage_test

import (
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/usage"
)

func mustSessionsOf(t *testing.T, sessions []usage.Session, requests []usage.Request) []usage.SessionTotals {
	t.Helper()
	totals, err := usage.SessionsOf(sessions, requests)
	assert.NoError(t, err)
	return totals
}

func TestSessionsOfRejectsSelfLink(t *testing.T) {
	scout := usage.Session{ID: "scout", ParentID: "scout", Kind: usage.SubagentSessionKind}

	got, err := usage.SessionsOf([]usage.Session{scout}, nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), `session "scout" is its own parent`)
	assert.Zero(t, got)
}

func TestSessionsOfRejectsParentCycle(t *testing.T) {
	sessions := []usage.Session{
		{ID: "shop", Kind: usage.MainSessionKind},
		{ID: "scout", ParentID: "reviewer", Kind: usage.SubagentSessionKind},
		{ID: "reviewer", ParentID: "research", Kind: usage.SubagentSessionKind},
		{ID: "research", ParentID: "scout", Kind: usage.SubagentSessionKind},
		{ID: "helper", ParentID: "scout", Kind: usage.SubagentSessionKind},
	}
	cases := []struct {
		name     string
		requests []usage.Request
	}{
		{
			name: "active sessions and a child outside the cycle",
			requests: []usage.Request{
				{SessionID: "shop", Cost: 10},
				{SessionID: "scout", Cost: 4},
				{SessionID: "helper", Cost: 2},
			},
		},
		{name: "no requests in the period"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := usage.SessionsOf(sessions, tc.requests)
			assert.Error(t, err)
			assert.Contains(t, err.Error(), "cycle")
			assert.Contains(t, err.Error(), "scout")
			assert.Contains(t, err.Error(), "reviewer")
			assert.Contains(t, err.Error(), "research")
			assert.NotContains(t, err.Error(), "helper")
			assert.NotContains(t, err.Error(), "shop")
			assert.Zero(t, got)
		})
	}
}

func TestSessionsOf(t *testing.T) {
	shop := usage.Session{
		ID: "s1", Project: "shop", Kind: usage.MainSessionKind,
		StartedAt: time.Date(2026, time.November, 2, 10, 0, 0, 0, time.UTC),
	}
	requests := []usage.Request{
		{SessionID: "s1", FirstAssistant: true, Input: 1000, CacheRead: 200, CacheWrite: 50, Output: 80, Cost: 14_000_000},
		{SessionID: "s1", Purpose: "title", Input: 150, Output: 10, Cost: 600_000},
	}

	want := []usage.SessionTotals{
		{
			Session: shop, Requests: 2, TotalTokens: 1490, Cost: 14_600_000, CostIncludingSubagents: 14_600_000,
			StartupPromptTokens: new(int64(1250)), PeakPromptTokens: new(int64(1250)),
		},
	}
	assert.Equal(t, want, mustSessionsOf(t, []usage.Session{shop}, requests))
}

func TestSessionsOfOnlySessionsWithRequests(t *testing.T) {
	inactive := usage.Session{ID: "s1", Kind: usage.MainSessionKind}
	scout := usage.Session{ID: "s2", Kind: usage.SubagentSessionKind, Agent: "scout", ParentID: "s1"}
	aborted := usage.Session{ID: "s3", Kind: usage.MainSessionKind}
	requests := []usage.Request{
		{SessionID: "s2", Purpose: "recap", Input: 400, Output: 20, Cost: 900_000},
		{SessionID: "s3", FirstAssistant: true}, // Aborted before any tokens were used.
	}

	want := []usage.SessionTotals{
		{Session: scout, Requests: 1, TotalTokens: 420, Cost: 900_000, CostIncludingSubagents: 900_000},
		{Session: aborted, Requests: 1, StartupPromptTokens: new(int64(0)), PeakPromptTokens: new(int64(0))},
	}
	assert.Equal(t, want, mustSessionsOf(t, []usage.Session{inactive, scout, aborted}, requests))
}

func TestSessionsOfPeakIgnoresOutputAndLargerHarnessCalls(t *testing.T) {
	shop := usage.Session{ID: "shop", Kind: usage.MainSessionKind}
	requests := []usage.Request{
		{SessionID: "shop", FirstAssistant: true, Input: 100, Output: 2000},
		{SessionID: "shop", Input: 200, CacheRead: 600, CacheWrite: 50, Output: 20},
		{SessionID: "shop", Purpose: "recap", Input: 3000},
		{SessionID: "shop", Input: 400},
	}

	got := mustSessionsOf(t, []usage.Session{shop}, requests)
	assert.Equal(t, new(int64(100)), got[0].StartupPromptTokens)
	assert.Equal(t, new(int64(850)), got[0].PeakPromptTokens)
}

func TestSessionsOfMessagesGrowthUsesSignedChangesInComposition(t *testing.T) {
	session := usage.Session{ID: "shop", Kind: usage.MainSessionKind}
	requests := []usage.Request{
		// Messages: 200 + 100 + 50 - 50 - 100 = 200.
		{SessionID: "shop", FirstAssistant: true, Input: 200, CacheRead: 100, CacheWrite: 50, Output: 80,
			Composition: &usage.Composition{ToolDefinitions: 50, Instructions: 100}},
		{SessionID: "shop", Purpose: "title", Input: 900},
		// Messages: 300, then -1 (an overestimate).
		{SessionID: "shop", Input: 500, Composition: &usage.Composition{ToolDefinitions: 20, Instructions: 180}},
		{SessionID: "shop", Input: 100, Composition: &usage.Composition{ToolDefinitions: 60, Instructions: 41}},
	}

	got := mustSessionsOf(t, []usage.Session{session}, requests)
	// The title is not a step. The two changes are +100 and -301.
	assert.Equal(t, new(-100.5), got[0].MessagesGrowthPerRequest)
}

func TestSessionsOfMessagesGrowthKeepsPairsOnBothSidesOfBreaks(t *testing.T) {
	session := usage.Session{ID: "shop", Kind: usage.MainSessionKind}
	reply := func(messages int64) usage.Request {
		return usage.Request{SessionID: session.ID, Input: messages, Composition: &usage.Composition{}}
	}
	afterCompaction := reply(400)
	afterCompaction.AfterContextBreak = true
	requests := []usage.Request{
		reply(100), reply(300), // +200
		{SessionID: "shop", Input: 900}, // missing composition
		reply(50), reply(20),            // -30
		afterCompaction, reply(410), reply(430), reply(430), // +10, +20, 0
	}

	got := mustSessionsOf(t, []usage.Session{session}, requests)
	// Weight all five pairs equally, not the three uninterrupted sequences.
	assert.Equal(t, new(40.0), got[0].MessagesGrowthPerRequest)
}

func TestSessionsOfMessagesGrowthDistinguishesZeroFromNoPair(t *testing.T) {
	sessions := []usage.Session{
		{ID: "shop", Kind: usage.MainSessionKind},
		{ID: "scout", Kind: usage.SubagentSessionKind, ParentID: "shop"},
	}
	requests := []usage.Request{
		{SessionID: "shop", Input: 100, Composition: &usage.Composition{Instructions: 100}, Cost: 2},
		{SessionID: "scout", Input: 70, Composition: &usage.Composition{}, Cost: 1},
		{SessionID: "scout", Input: 120}, // breaks the scout's sequence, not shop's
		{SessionID: "scout", Input: 30, Composition: &usage.Composition{}},
		{SessionID: "shop", Input: 200, Composition: &usage.Composition{Instructions: 200}},
	}

	got := mustSessionsOf(t, sessions, requests)
	assert.Equal(t, new(0.0), got[0].MessagesGrowthPerRequest)
	assert.Equal(t, (*float64)(nil), got[1].MessagesGrowthPerRequest)
}

func TestSessionsOfOrdersParentAndSubagentByOwnCost(t *testing.T) {
	shop := usage.Session{ID: "s1", Kind: usage.MainSessionKind, Project: "shop"}
	scout := usage.Session{ID: "s2", Kind: usage.SubagentSessionKind, Project: "shop", ParentID: "s1", Agent: "scout"}
	requests := []usage.Request{
		{SessionID: "s1", Input: 5000, Output: 500, Cost: 3_000_000},
		{SessionID: "s2", Input: 750, Output: 50, Cost: 2_500_000},
		{SessionID: "s1", Purpose: "title", Input: 250, Output: 20, Cost: 600_000},
		{SessionID: "s2", Purpose: "recap", Input: 180, Output: 20, Cost: 1_200_000},
	}

	// The scout still comes first. Its reply and recap add to the parent's
	// cost including subagents, not the parent's own requests, tokens or cost.
	want := []usage.SessionTotals{
		{Session: scout, Requests: 2, TotalTokens: 1000, Cost: 3_700_000, CostIncludingSubagents: 3_700_000, PeakPromptTokens: new(int64(750))},
		{Session: shop, Requests: 2, TotalTokens: 5770, Cost: 3_600_000, CostIncludingSubagents: 7_300_000, PeakPromptTokens: new(int64(5000))},
	}
	assert.Equal(t, want, mustSessionsOf(t, []usage.Session{shop, scout}, requests))
	assert.Equal(t, want, mustSessionsOf(t, []usage.Session{scout, shop}, requests))
}

func TestSessionsOfNestedDelegation(t *testing.T) {
	// Shop delegated to scout and research. Scout delegated to reviewer.
	shop := usage.Session{ID: "shop", Kind: usage.MainSessionKind}
	scout := usage.Session{ID: "scout", ParentID: "shop", Kind: usage.SubagentSessionKind}
	research := usage.Session{ID: "research", ParentID: "shop", Kind: usage.SubagentSessionKind}
	reviewer := usage.Session{ID: "reviewer", ParentID: "scout", Kind: usage.SubagentSessionKind}
	sessions := []usage.Session{shop, research, scout, reviewer}
	requests := []usage.Request{
		{SessionID: "scout", Input: 400, Cost: 4},
		{SessionID: "shop", Input: 1000, Cost: 10},
		{SessionID: "reviewer", Input: 300, Cost: 3},
		{SessionID: "research", Input: 200, Cost: 2},
	}

	t.Run("both branches contribute once, including the reviewer's work", func(t *testing.T) {
		want := []usage.SessionTotals{
			{Session: shop, Requests: 1, TotalTokens: 1000, Cost: 10, CostIncludingSubagents: 19, PeakPromptTokens: new(int64(1000))},
			{Session: scout, Requests: 1, TotalTokens: 400, Cost: 4, CostIncludingSubagents: 7, PeakPromptTokens: new(int64(400))},
			{Session: reviewer, Requests: 1, TotalTokens: 300, Cost: 3, CostIncludingSubagents: 3, PeakPromptTokens: new(int64(300))},
			{Session: research, Requests: 1, TotalTokens: 200, Cost: 2, CostIncludingSubagents: 2, PeakPromptTokens: new(int64(200))},
		}
		assert.Equal(t, want, mustSessionsOf(t, sessions, requests))
		assert.Equal(t, want, mustSessionsOf(t, []usage.Session{reviewer, scout, research, shop}, requests))
	})

	t.Run("the reviewer still contributes when the scout's request predates the period", func(t *testing.T) {
		want := []usage.SessionTotals{
			{Session: shop, Requests: 1, TotalTokens: 1000, Cost: 10, CostIncludingSubagents: 15, PeakPromptTokens: new(int64(1000))},
			{Session: reviewer, Requests: 1, TotalTokens: 300, Cost: 3, CostIncludingSubagents: 3, PeakPromptTokens: new(int64(300))},
			{Session: research, Requests: 1, TotalTokens: 200, Cost: 2, CostIncludingSubagents: 2, PeakPromptTokens: new(int64(200))},
		}
		assert.Equal(t, want, mustSessionsOf(t, sessions, requests[1:]))
	})
}

func TestSessionsOfMissingParentKeepsSubtreeSeparate(t *testing.T) {
	unrelated := usage.Session{ID: "blog", Kind: usage.MainSessionKind}
	reviewer := usage.Session{ID: "reviewer", ParentID: "scout", Kind: usage.SubagentSessionKind}
	requests := []usage.Request{
		{SessionID: "blog", Input: 600, Cost: 6},
		{SessionID: "scout", Input: 500, Cost: 5},
		{SessionID: "reviewer", Input: 300, Cost: 3},
	}

	// The parent ID may be recoverable even when its file isn't present.
	for _, parentID := range []string{"absent", ""} {
		scout := usage.Session{ID: "scout", ParentID: parentID, Kind: usage.SubagentSessionKind}
		want := []usage.SessionTotals{
			{Session: unrelated, Requests: 1, TotalTokens: 600, Cost: 6, CostIncludingSubagents: 6, PeakPromptTokens: new(int64(600))},
			{Session: scout, Requests: 1, TotalTokens: 500, Cost: 5, CostIncludingSubagents: 8, PeakPromptTokens: new(int64(500))},
			{Session: reviewer, Requests: 1, TotalTokens: 300, Cost: 3, CostIncludingSubagents: 3, PeakPromptTokens: new(int64(300))},
		}
		got := mustSessionsOf(t, []usage.Session{unrelated, reviewer, scout}, requests)
		assert.Equal(t, want, got, "parent ID %q", parentID)
	}
}

func TestSessionsOfBreaksCostTiesByTotalTokensThenID(t *testing.T) {
	sessions := []usage.Session{
		{ID: "s2", Kind: usage.MainSessionKind},
		{ID: "s1", Kind: usage.MainSessionKind},
		{ID: "s3", Kind: usage.MainSessionKind},
	}
	requests := []usage.Request{
		{SessionID: "s2", Input: 400, Output: 100, Cost: 500_000},
		{SessionID: "s1", Input: 200, CacheRead: 250, Output: 50, Cost: 500_000},
		{SessionID: "s3", Input: 300, Output: 300, Cost: 500_000},
	}

	// s3 leads with 600 tokens despite the smallest prompt. The other two
	// tie at 500 tokens and must come in ID order, not request order.
	var ids []string
	for _, row := range mustSessionsOf(t, sessions, requests) {
		ids = append(ids, row.Session.ID)
	}
	assert.Equal(t, []string{"s3", "s1", "s2"}, ids)
}
