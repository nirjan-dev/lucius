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
// Only measured starts contribute to the start-up sum and mean.
type SessionGroupTotals struct {
	Name                    string // kind, agent definition or project; empty if unknown
	Sessions                int
	Requests                int
	Cost                    NanoUSD
	StartupSessions         int // sessions whose first assistant request is in the period
	StartupPromptTokens     int64
	MeanStartupPromptTokens *float64 // nil when no start-up was measured
	// Only project groups measure Instructions once per user prompt.
	InstructionSamples    int
	MeanInstructionTokens *float64 // nil when no samples were measured
}

// SessionGroupsOf groups the active rows from SessionsOf and uses the same
// period's requests for per-prompt Instructions. Delegated work belongs to
// the session that did it. Lists sort by descending cost, then descending
// requests, then ascending name.
func SessionGroupsOf(sessions []SessionTotals, requests []Request) SessionGroups {
	byKind, byAgent, byProject := newGroupBuilder(), newGroupBuilder(), newGroupBuilder()
	projectBySession := make(map[string]int, len(sessions))
	for i := range sessions {
		row := &sessions[i]
		byKind.add(string(row.Session.Kind), row)
		projectBySession[row.Session.ID] = byProject.add(row.Session.Project, row)
		if row.Session.Kind == SubagentSessionKind {
			byAgent.add(row.Session.Agent, row)
		}
	}
	measureInstructions(byProject.rows, projectBySession, requests)
	return SessionGroups{
		ByKind:    byKind.sorted(),
		ByAgent:   byAgent.sorted(),
		ByProject: byProject.sorted(),
	}
}

// A prompt's estimate may be reused by many requests. Take it once, before
// sorting changes the project row indices.
func measureInstructions(projects []SessionGroupTotals, projectBySession map[string]int, requests []Request) {
	tokens := make([]int64, len(projects))
	for i := range requests {
		r := &requests[i]
		if !r.FirstAfterUserPrompt || r.Composition == nil {
			continue
		}
		project := projectBySession[r.SessionID]
		projects[project].InstructionSamples++
		tokens[project] += r.Composition.Instructions
	}
	for i := range projects {
		if n := projects[i].InstructionSamples; n > 0 {
			projects[i].MeanInstructionTokens = new(float64(tokens[i]) / float64(n))
		}
	}
}

type groupBuilder struct {
	byName map[string]int
	rows   []SessionGroupTotals
}

func newGroupBuilder() groupBuilder {
	return groupBuilder{byName: make(map[string]int), rows: []SessionGroupTotals{}}
}

func (b *groupBuilder) add(name string, session *SessionTotals) int {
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
	if session.StartupPromptTokens != nil {
		group.StartupSessions++
		group.StartupPromptTokens += *session.StartupPromptTokens
	}
	return i
}

func (b *groupBuilder) sorted() []SessionGroupTotals {
	for i := range b.rows {
		group := &b.rows[i]
		if group.StartupSessions > 0 {
			group.MeanStartupPromptTokens = new(float64(group.StartupPromptTokens) / float64(group.StartupSessions))
		}
	}
	slices.SortFunc(b.rows, func(a, b SessionGroupTotals) int {
		return cmp.Or(
			cmp.Compare(b.Cost, a.Cost),
			cmp.Compare(b.Requests, a.Requests),
			cmp.Compare(a.Name, b.Name),
		)
	})
	return b.rows
}
