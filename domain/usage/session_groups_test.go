package usage_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/usage"
)

func TestSessionGroupsCountEachSessionsOwnSpendOnce(t *testing.T) {
	sessions := []usage.SessionTotals{
		{
			Session:  usage.Session{ID: "main", Kind: usage.MainSessionKind, Project: "shop"},
			Requests: 10, Cost: 20_000, CostIncludingSubagents: 60_000,
		},
		{
			Session:  usage.Session{ID: "child", ParentID: "main", Kind: usage.SubagentSessionKind, Agent: "Scout", Project: "shop"},
			Requests: 2, Cost: 30_000, CostIncludingSubagents: 40_000,
		},
		{
			Session:  usage.Session{ID: "grandchild", ParentID: "child", Kind: usage.SubagentSessionKind, Agent: "Scout", Project: "blog"},
			Requests: 3, Cost: 10_000, CostIncludingSubagents: 10_000,
		},
		{
			Session:  usage.Session{ID: "unnamed", ParentID: "absent", Kind: usage.SubagentSessionKind},
			Requests: 1,
		},
	}

	got := usage.SessionGroupsOf(sessions)
	assert.Equal(t, []usage.SessionGroupTotals{
		{Name: "subagent", Sessions: 3, Requests: 6, Cost: 40_000},
		{Name: "main", Sessions: 1, Requests: 10, Cost: 20_000},
	}, got.ByKind)
	assert.Equal(t, []usage.SessionGroupTotals{
		{Name: "Scout", Sessions: 2, Requests: 5, Cost: 40_000},
		{Name: "", Sessions: 1, Requests: 1},
	}, got.ByAgent)
	// The grandchild works in blog, not in its parent's project.
	assert.Equal(t, []usage.SessionGroupTotals{
		{Name: "shop", Sessions: 2, Requests: 12, Cost: 50_000},
		{Name: "blog", Sessions: 1, Requests: 3, Cost: 10_000},
		{Name: "", Sessions: 1, Requests: 1},
	}, got.ByProject)
}

func TestSessionGroupsAverageOnlyMeasuredStarts(t *testing.T) {
	sessions := []usage.SessionTotals{
		{
			Session:  usage.Session{ID: "earlier", Kind: usage.SubagentSessionKind, Agent: "scout", Project: "shop"},
			Requests: 4, PeakPromptTokens: new(int64(9000)),
		},
		{
			Session:  usage.Session{ID: "started", Kind: usage.SubagentSessionKind, Agent: "scout", Project: "shop"},
			Requests: 2, StartupPromptTokens: new(int64(501)), PeakPromptTokens: new(int64(1500)),
		},
		{
			Session:  usage.Session{ID: "aborted", Kind: usage.SubagentSessionKind, Agent: "scout", Project: "blog"},
			Requests: 1, StartupPromptTokens: new(int64(0)), PeakPromptTokens: new(int64(0)),
		},
		{
			Session:  usage.Session{ID: "title-only", Kind: usage.MainSessionKind, Project: "wiki"},
			Requests: 1,
		},
	}

	// A zero-token start contributes to the denominator. An earlier start
	// and a harness call contribute to neither the count nor the sum.
	want := usage.SessionGroups{
		ByKind: []usage.SessionGroupTotals{
			{
				Name: "subagent", Sessions: 3, Requests: 7,
				StartupSessions: 2, StartupPromptTokens: 501, MeanStartupPromptTokens: new(250.5),
			},
			{Name: "main", Sessions: 1, Requests: 1},
		},
		ByAgent: []usage.SessionGroupTotals{
			{
				Name: "scout", Sessions: 3, Requests: 7,
				StartupSessions: 2, StartupPromptTokens: 501, MeanStartupPromptTokens: new(250.5),
			},
		},
		ByProject: []usage.SessionGroupTotals{
			{
				Name: "shop", Sessions: 2, Requests: 6,
				StartupSessions: 1, StartupPromptTokens: 501, MeanStartupPromptTokens: new(501.0),
			},
			{Name: "blog", Sessions: 1, Requests: 1, StartupSessions: 1, MeanStartupPromptTokens: new(0.0)},
			{Name: "wiki", Sessions: 1, Requests: 1},
		},
	}
	assert.Equal(t, want, usage.SessionGroupsOf(sessions))
}

func TestSessionGroupsBreakCostTiesByRequestsThenExactName(t *testing.T) {
	sessions := []usage.SessionTotals{
		{Session: usage.Session{ID: "a", Kind: usage.SubagentSessionKind, Agent: "review", Project: "shop"}, Requests: 2, Cost: 7},
		{Session: usage.Session{ID: "b", Kind: usage.SubagentSessionKind, Agent: "Review", Project: "Shop"}, Requests: 2, Cost: 7},
		{Session: usage.Session{ID: "c", Kind: usage.SubagentSessionKind}, Requests: 2, Cost: 7},
		{Session: usage.Session{ID: "d", Kind: usage.SubagentSessionKind, Agent: "writer", Project: "wiki"}, Requests: 3, Cost: 7},
		{Session: usage.Session{ID: "e", Kind: usage.MainSessionKind, Project: "Unknown"}, Requests: 9, Cost: 28},
	}

	want := usage.SessionGroups{
		ByKind: []usage.SessionGroupTotals{
			{Name: "main", Sessions: 1, Requests: 9, Cost: 28},
			{Name: "subagent", Sessions: 4, Requests: 9, Cost: 28},
		},
		ByAgent: []usage.SessionGroupTotals{
			{Name: "writer", Sessions: 1, Requests: 3, Cost: 7},
			{Name: "", Sessions: 1, Requests: 2, Cost: 7},
			{Name: "Review", Sessions: 1, Requests: 2, Cost: 7},
			{Name: "review", Sessions: 1, Requests: 2, Cost: 7},
		},
		ByProject: []usage.SessionGroupTotals{
			{Name: "Unknown", Sessions: 1, Requests: 9, Cost: 28},
			{Name: "wiki", Sessions: 1, Requests: 3, Cost: 7},
			{Name: "", Sessions: 1, Requests: 2, Cost: 7},
			{Name: "Shop", Sessions: 1, Requests: 2, Cost: 7},
			{Name: "shop", Sessions: 1, Requests: 2, Cost: 7},
		},
	}
	assert.Equal(t, want, usage.SessionGroupsOf(sessions))
}
