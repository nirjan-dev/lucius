package usage_test

import (
	"maps"
	"reflect"
	"testing"

	"pgregory.net/rapid"

	"github.com/nirjan-dev/lucius/domain/usage"
)

func (f sessionForest) totals(t *rapid.T) []usage.SessionTotals {
	rows, err := usage.SessionsOf(f.sessions, f.requests)
	if err != nil {
		t.Fatalf("valid session forest rejected: %v", err)
	}
	return rows
}

// Every active session owns exactly its requests' cost. Summing those rows
// must give the same spend as grouping the requests by model.
func TestPropertySessionsConserveOwnCost(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		f := sessionForestGen().Draw(t, "forest")
		own := make(map[string]usage.NanoUSD)
		for _, r := range f.requests {
			own[r.SessionID] += r.Cost
		}

		var bySession, byModel usage.NanoUSD
		for _, row := range f.totals(t) {
			id := row.Session.ID
			want, active := own[id]
			if !active {
				t.Fatalf("unexpected or repeated session %q", id)
			}
			if row.Cost != want {
				t.Fatalf("session %q own cost: want %d, got %d", id, want, row.Cost)
			}
			delete(own, id)
			bySession += row.Cost
		}
		if len(own) != 0 {
			t.Fatalf("missing active sessions: %v", own)
		}
		for _, model := range usage.Totals(f.requests) {
			byModel += model.Cost
		}
		if bySession != byModel {
			t.Fatalf("total cost by session: %d, by model: %d", bySession, byModel)
		}
	})
}

// Follow each request to its ancestors instead of rolling up subtree totals.
// Inactive sessions pass the request through but don't get a row.
func TestPropertySessionsIncludeDescendantCostsOnce(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		f := sessionForestGen().Draw(t, "forest")
		parent := make(map[string]string, len(f.sessions))
		for _, s := range f.sessions {
			parent[s.ID] = s.ParentID
		}

		want := make(map[string]usage.NanoUSD)
		for _, r := range f.requests {
			want[r.SessionID] = 0
		}
		for _, r := range f.requests {
			for id := r.SessionID; id != ""; id = parent[id] {
				if _, active := want[id]; active {
					want[id] += r.Cost
				}
			}
		}

		got := make(map[string]usage.NanoUSD, len(want))
		for _, row := range f.totals(t) {
			got[row.Session.ID] = row.CostIncludingSubagents
		}
		if !maps.Equal(want, got) {
			t.Fatalf("cost including subagents by session\nwant: %v\ngot:  %v", want, got)
		}
	})
}

// These forests have no compositions, so none of their measures depend on
// request order. Shuffle one input at a time; even tied rows must stay put.
func TestPropertySessionsIgnoreInputOrder(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		f := sessionForestGen().Draw(t, "forest")
		want := f.totals(t)

		shuffled := f
		shuffled.sessions = rapid.Permutation(f.sessions).Draw(t, "shuffled sessions")
		if got := shuffled.totals(t); !reflect.DeepEqual(want, got) {
			t.Fatalf("session order changed the rows\noriginal: %+v\nshuffled: %+v", want, got)
		}

		shuffled = f
		shuffled.requests = rapid.Permutation(f.requests).Draw(t, "shuffled requests")
		if got := shuffled.totals(t); !reflect.DeepEqual(want, got) {
			t.Fatalf("request order changed the rows\noriginal: %+v\nshuffled: %+v", want, got)
		}
	})
}
