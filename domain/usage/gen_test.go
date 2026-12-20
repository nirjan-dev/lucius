package usage_test

import (
	"strconv"

	"pgregory.net/rapid"

	"github.com/nirjan-dev/lucius/domain/usage"
)

// models is deliberately short, so generated requests often share a model
// and the summing and ordering code gets exercised.
var models = []string{"acme/large-1", "acme/medium-1", "acme/small-1"}

// requestGen generates one Request. Ranges are small on purpose: counts stay
// far from int64 overflow, and costs come in whole cents (10 million
// nano-dollars), so two models often tie on cost and the token and name
// tie-breaks get tested too.
func requestGen() *rapid.Generator[usage.Request] {
	return rapid.Custom(func(t *rapid.T) usage.Request {
		return usage.Request{
			Model:      rapid.SampledFrom(models).Draw(t, "model"),
			Input:      rapid.Int64Range(0, 10_000).Draw(t, "input"),
			Output:     rapid.Int64Range(0, 10_000).Draw(t, "output"),
			CacheRead:  rapid.Int64Range(0, 10_000).Draw(t, "cacheRead"),
			CacheWrite: rapid.Int64Range(0, 10_000).Draw(t, "cacheWrite"),
			Cost:       usage.NanoUSD(rapid.Int64Range(0, 5).Draw(t, "cents") * 10_000_000),
		}
	})
}

// requestsGen generates up to 50 requests, including none.
func requestsGen() *rapid.Generator[[]usage.Request] {
	return rapid.SliceOfN(requestGen(), 0, 50)
}

type sessionForest struct {
	sessions []usage.Session
	requests []usage.Request
}

// A known parent always precedes its children, so shrinking a forest cannot
// create a cycle. A session may have no requests but still have children.
func sessionForestGen() *rapid.Generator[sessionForest] {
	// Repeated titles and zero-usage aborts give exact ties as well as
	// harness-only sessions and costs smaller than a cent.
	request := rapid.OneOf(
		requestGen(),
		rapid.Just(usage.Request{Model: "acme/small-1", Purpose: "title", Input: 100, Output: 10, Cost: 1}),
		rapid.Just(usage.Request{Model: "acme/large-1"}),
	)
	return rapid.Custom(func(t *rapid.T) sessionForest {
		n := rapid.IntRange(0, 16).Draw(t, "sessions")
		f := sessionForest{sessions: make([]usage.Session, n)}
		for i := range f.sessions {
			s := &f.sessions[i]
			s.ID = "s" + strconv.Itoa(i)
			s.Kind = usage.SubagentSessionKind
			switch parent := rapid.IntRange(-2, i-1).Draw(t, "parent"); parent {
			case -2:
				s.Kind = usage.MainSessionKind
			case -1:
				s.ParentID = rapid.SampledFrom([]string{"absent", ""}).Draw(t, "missing parent")
			default:
				s.ParentID = f.sessions[parent].ID
			}

			firstAssistant := true
			for range rapid.IntRange(0, 4).Draw(t, "requests") {
				r := request.Draw(t, "request")
				r.SessionID = s.ID
				if r.Purpose == "" && firstAssistant {
					r.FirstAssistant = true
					firstAssistant = false
				}
				f.requests = append(f.requests, r)
			}
		}
		return f
	})
}
