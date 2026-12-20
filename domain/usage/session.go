package usage

import (
	"cmp"
	"slices"
	"time"
)

// SessionKind distinguishes an independent session from delegated work.
type SessionKind string

const (
	MainSessionKind     SessionKind = "main"
	SubagentSessionKind SessionKind = "subagent"
)

// Session describes one conversation, independent of the report period.
type Session struct {
	ID        string
	ParentID  string // empty for main sessions and unresolved subagent links
	Project   string
	Kind      SessionKind
	Agent     string // the agent definition, empty for main or unnamed sessions
	StartedAt time.Time
}

// SessionTotals counts the session's own requests in the report period.
type SessionTotals struct {
	Session     Session
	Requests    int
	TotalTokens int64
	Cost        NanoUSD
}

// SessionsOf sums each session's own requests, including harness calls.
// Only sessions with requests in the period appear, ordered by descending
// cost, then descending total tokens, then ascending session ID.
func SessionsOf(sessions []Session, requests []Request) []SessionTotals {
	totals := make([]SessionTotals, 0, min(len(sessions), len(requests)))
	byID := make(map[string]int)
	for _, r := range requests {
		i, active := byID[r.SessionID]
		if !active {
			i = len(totals)
			byID[r.SessionID] = i
			totals = append(totals, SessionTotals{})
		}
		row := &totals[i]
		row.Requests++
		row.TotalTokens += r.PromptTokens() + r.Output
		row.Cost += r.Cost
	}

	for i := range sessions {
		if row, active := byID[sessions[i].ID]; active {
			totals[row].Session = sessions[i]
		}
	}

	slices.SortFunc(totals, func(a, b SessionTotals) int {
		return cmp.Or(
			cmp.Compare(b.Cost, a.Cost),
			cmp.Compare(b.TotalTokens, a.TotalTokens),
			cmp.Compare(a.Session.ID, b.Session.ID),
		)
	})
	return totals
}
