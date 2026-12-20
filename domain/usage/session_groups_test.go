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
