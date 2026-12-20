package usage

import (
	"cmp"
	"slices"
)

// SessionGroups breaks down the same period's sessions three ways.
// Only subagent sessions contribute to ByAgent, including unnamed ones.
type SessionGroups struct {
	ByKind    []SessionGroupTotals
	ByAgent   []SessionGroupTotals
	ByProject []SessionGroupTotals
}

// SessionGroupTotals counts sessions, their requests and their own cost.
type SessionGroupTotals struct {
	Name     string // kind, agent definition or project; empty if unknown
	Sessions int
	Requests int
	Cost     NanoUSD
}

// SessionGroupsOf groups the active rows from SessionsOf, counting delegated
// work only in the session that did it. Each list sorts by descending cost,
// then descending requests, then ascending name.
func SessionGroupsOf(sessions []SessionTotals) SessionGroups {
	byKind, byAgent, byProject := newGroupBuilder(), newGroupBuilder(), newGroupBuilder()
	for i := range sessions {
		row := &sessions[i]
		byKind.add(string(row.Session.Kind), row)
		byProject.add(row.Session.Project, row)
		if row.Session.Kind == SubagentSessionKind {
			byAgent.add(row.Session.Agent, row)
		}
	}
	return SessionGroups{
		ByKind:    byKind.sorted(),
		ByAgent:   byAgent.sorted(),
		ByProject: byProject.sorted(),
	}
}

type groupBuilder struct {
	byName map[string]int
	rows   []SessionGroupTotals
}

func newGroupBuilder() groupBuilder {
	return groupBuilder{byName: make(map[string]int), rows: []SessionGroupTotals{}}
}

func (b *groupBuilder) add(name string, session *SessionTotals) {
	i, found := b.byName[name]
	if !found {
		i = len(b.rows)
		b.byName[name] = i
		b.rows = append(b.rows, SessionGroupTotals{Name: name})
	}
	group := &b.rows[i]
	group.Sessions++
	group.Requests += session.Requests
	group.Cost += session.Cost
}

func (b *groupBuilder) sorted() []SessionGroupTotals {
	slices.SortFunc(b.rows, func(a, b SessionGroupTotals) int {
		return cmp.Or(
			cmp.Compare(b.Cost, a.Cost),
			cmp.Compare(b.Requests, a.Requests),
			cmp.Compare(a.Name, b.Name),
		)
	})
	return b.rows
}
