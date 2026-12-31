package usage

import (
	"cmp"
	"fmt"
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
// Only CostIncludingSubagents also includes work delegated to other sessions.
type SessionTotals struct {
	Session                  Session
	Requests                 int
	TotalTokens              int64
	Cost                     NanoUSD
	CostIncludingSubagents   NanoUSD
	StartupPromptTokens      *int64   // nil when the first assistant request is outside the period or copied from another session
	PeakPromptTokens         *int64   // nil when there are no assistant requests in the period
	MessagesGrowthPerRequest *float64 // nil when no consecutive prompts are comparable
}

func (t *SessionTotals) add(r *Request, growth *messagesGrowth) {
	prompt := r.PromptTokens()
	t.Requests++
	t.TotalTokens += prompt + r.Output
	t.Cost += r.Cost
	if r.Purpose != "" {
		return
	}
	if r.FirstAssistant {
		t.StartupPromptTokens = new(prompt)
	}
	if t.PeakPromptTokens == nil {
		t.PeakPromptTokens = new(prompt)
	} else {
		*t.PeakPromptTokens = max(*t.PeakPromptTokens, prompt)
	}
	growth.add(r, prompt)
}

type messagesGrowth struct {
	previous    int64
	hasPrevious bool
	change      int64
	pairs       int
}

func (g *messagesGrowth) add(r *Request, prompt int64) {
	if r.Composition == nil {
		g.hasPrevious = false
		return
	}
	messages := r.Composition.messages(prompt)
	if g.hasPrevious && !r.AfterContextBreak {
		g.change += messages - g.previous
		g.pairs++
	}
	g.previous = messages
	g.hasPrevious = true
}

func (g *messagesGrowth) mean() *float64 {
	if g.pairs == 0 {
		return nil
	}
	return new(float64(g.change) / float64(g.pairs))
}

// A session can pass spend up to its parent even when it has no report row.
type sessionNode struct {
	parent    *sessionNode
	pending   int // children whose costs have not arrived yet
	delegated NanoUSD
	row       int // -1 if the session has no requests in the period
	growth    messagesGrowth
}

// SessionsOf sums each session's own requests, including harness calls.
// Requests from different sessions may interleave. Within a session,
// Messages growth follows the order in which the requests were recorded.
// Only sessions with requests in the period appear, ordered by descending
// cost, then descending total tokens, then ascending session ID.
// A parent cycle invalidates the whole report, even outside the period.
func SessionsOf(sessions []Session, requests []Request) ([]SessionTotals, error) {
	nodes := make([]sessionNode, len(sessions))
	byID := make(map[string]int, len(sessions))
	for i := range sessions {
		byID[sessions[i].ID] = i
		nodes[i].row = -1
	}
	for i := range sessions {
		parent, linked := byID[sessions[i].ParentID]
		if !linked {
			continue
		}
		if parent == i {
			return nil, fmt.Errorf("session %q is its own parent", sessions[i].ID)
		}
		nodes[i].parent = &nodes[parent]
		nodes[parent].pending++
	}

	totals := make([]SessionTotals, 0, min(len(sessions), len(requests)))
	for j := range requests {
		r := &requests[j]
		i := byID[r.SessionID]
		node := &nodes[i]
		if node.row < 0 {
			node.row = len(totals)
			totals = append(totals, SessionTotals{Session: sessions[i]})
		}
		totals[node.row].add(r, &node.growth)
	}
	if err := finalizeSessions(sessions, nodes, totals); err != nil {
		return nil, err
	}

	slices.SortFunc(totals, func(a, b SessionTotals) int {
		return cmp.Or(
			cmp.Compare(b.Cost, a.Cost),
			cmp.Compare(b.TotalTokens, a.TotalTokens),
			cmp.Compare(a.Session.ID, b.Session.ID),
		)
	})
	return totals, nil
}

// Start with leaves. A parent is ready only after every child has passed
// along its whole subtree's cost.
func finalizeSessions(sessions []Session, nodes []sessionNode, totals []SessionTotals) error {
	ready := make([]*sessionNode, 0, len(nodes))
	for i := range nodes {
		if nodes[i].pending == 0 {
			ready = append(ready, &nodes[i])
		}
	}

	// Recheck the length each time: range would skip newly ready parents.
	for i := 0; i < len(ready); i++ {
		node := ready[i]
		cost := node.delegated
		if node.row >= 0 {
			row := &totals[node.row]
			cost += row.Cost
			row.CostIncludingSubagents = cost
			row.MessagesGrowthPerRequest = node.growth.mean()
		}
		if parent := node.parent; parent != nil {
			parent.delegated += cost
			parent.pending--
			if parent.pending == 0 {
				ready = append(ready, parent)
			}
		}
	}
	if len(ready) == len(nodes) {
		return nil
	}

	// Each session has at most one parent, so only cycle members can
	// still be waiting for a child. Report their IDs in a stable order.
	var ids []string
	for i := range nodes {
		if nodes[i].pending > 0 {
			ids = append(ids, sessions[i].ID)
		}
	}
	slices.Sort(ids)
	return fmt.Errorf("sessions in parent cycles: %q", ids)
}
