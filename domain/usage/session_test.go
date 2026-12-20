package usage_test

import (
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/usage"
)

func TestSessionsOf(t *testing.T) {
	shop := usage.Session{
		ID: "s1", Project: "shop", Kind: usage.MainSessionKind,
		StartedAt: time.Date(2026, time.November, 2, 10, 0, 0, 0, time.UTC),
	}
	requests := []usage.Request{
		{SessionID: "s1", Input: 1000, CacheRead: 200, CacheWrite: 50, Output: 80, Cost: 14_000_000},
		{SessionID: "s1", Purpose: "title", Input: 150, Output: 10, Cost: 600_000},
	}

	want := []usage.SessionTotals{
		{Session: shop, Requests: 2, TotalTokens: 1490, Cost: 14_600_000},
	}
	assert.Equal(t, want, usage.SessionsOf([]usage.Session{shop}, requests))
}

func TestSessionsOfOnlySessionsWithRequests(t *testing.T) {
	inactive := usage.Session{ID: "s1", Kind: usage.MainSessionKind}
	scout := usage.Session{ID: "s2", Kind: usage.SubagentSessionKind, Agent: "scout", ParentID: "s1"}
	aborted := usage.Session{ID: "s3", Kind: usage.MainSessionKind}
	requests := []usage.Request{
		{SessionID: "s2", Purpose: "recap", Input: 400, Output: 20, Cost: 900_000},
		{SessionID: "s3"}, // Aborted before any tokens were used.
	}

	want := []usage.SessionTotals{
		{Session: scout, Requests: 1, TotalTokens: 420, Cost: 900_000},
		{Session: aborted, Requests: 1},
	}
	assert.Equal(t, want, usage.SessionsOf([]usage.Session{inactive, scout, aborted}, requests))
}

func TestSessionsOfOrdersParentAndSubagentByOwnCost(t *testing.T) {
	shop := usage.Session{ID: "s1", Kind: usage.MainSessionKind, Project: "shop"}
	scout := usage.Session{ID: "s2", Kind: usage.SubagentSessionKind, Project: "shop", ParentID: "s1", Agent: "scout"}
	requests := []usage.Request{
		{SessionID: "s1", Input: 5000, Output: 500, Cost: 3_000_000},
		{SessionID: "s2", Input: 750, Output: 50, Cost: 2_500_000},
		{SessionID: "s1", Purpose: "title", Input: 250, Output: 20, Cost: 600_000},
		{SessionID: "s2", Input: 180, Output: 20, Cost: 1_200_000},
	}

	// The scout spent more despite using fewer tokens than its parent.
	want := []usage.SessionTotals{
		{Session: scout, Requests: 2, TotalTokens: 1000, Cost: 3_700_000},
		{Session: shop, Requests: 2, TotalTokens: 5770, Cost: 3_600_000},
	}
	assert.Equal(t, want, usage.SessionsOf([]usage.Session{shop, scout}, requests))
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
	for _, row := range usage.SessionsOf(sessions, requests) {
		ids = append(ids, row.Session.ID)
	}
	assert.Equal(t, []string{"s3", "s1", "s2"}, ids)
}
