package usage_test

import (
	"fmt"
	"testing"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/usage"
)

var testSettings = usage.HarnessSettings{
	TurnOff: func(purpose string) string {
		if purpose == "recap" {
			return "recaps: off"
		}
		return ""
	},
	CompactEarlier: "compact.at",
}

// quietReport has enough evidence for every rule and stays below every limit:
// $1 over 10 equal sessions, 100 requests, and 1,000,000 prompt tokens that
// are 10% tool definitions, 10% instructions and 80% messages.
func quietReport() *usage.Report {
	r := &usage.Report{
		Models: []usage.ModelTotals{{Model: "acme/large-1", Requests: 100, Cost: 1_000_000_000}},
		Context: usage.ContextTotals{
			ToolDefinitions: usage.ContextPart{Tokens: 100_000, Requests: 100},
			Instructions:    usage.ContextPart{Tokens: 100_000, Requests: 100},
			Messages:        usage.ContextPart{Tokens: 800_000, Requests: 100},
			PromptTokens:    1_000_000,
		},
		RequestEndReasons: []usage.RequestEndReasonTotals{{Model: "acme/large-1", Reason: usage.FinishedReason, Requests: 100}},
	}
	for i := range 10 {
		r.Sessions = append(r.Sessions, usage.SessionTotals{
			Session: usage.Session{ID: fmt.Sprintf("s%d", i)}, Requests: 10, Cost: 100_000_000, PeakPromptTokens: new(int64(20_000)),
		})
	}
	return r
}

func TestFindingsOfAQuietReport(t *testing.T) {
	assert.Equal(t, usage.Findings{}, usage.FindingsOf(quietReport(), testSettings))
}

func TestFindingsOfLimits(t *testing.T) {
	features := func(purposes ...usage.PurposeTotals) []usage.HarnessCallTotals {
		return []usage.HarnessCallTotals{{Category: usage.FeatureCategory, Purposes: purposes}}
	}
	recapAt := usage.PurposeTotals{Purpose: "recap", Requests: 4, PromptTokens: 900, Cost: 50_000_000}
	cases := []struct {
		name   string
		change func(r *usage.Report)
		want   []usage.Finding
	}{
		{
			name:   "a feature at 5% of cost",
			change: func(r *usage.Report) { r.HarnessCalls = features(recapAt) },
			want: []usage.Finding{usage.CostlyFeatures{Features: []usage.CostlyFeature{
				{PurposeTotals: recapAt, Share: 500, Setting: "recaps: off"},
			}}},
		},
		{
			name: "a feature just below 5% of cost",
			change: func(r *usage.Report) {
				r.HarnessCalls = features(usage.PurposeTotals{Purpose: "recap", Cost: 49_999_999})
			},
		},
		{
			name: "two features share a finding, and the cheap one is left out",
			change: func(r *usage.Report) {
				r.HarnessCalls = features(
					usage.PurposeTotals{Purpose: "guess", Cost: 80_000_000}, recapAt, usage.PurposeTotals{Purpose: "title", Cost: 1},
				)
			},
			want: []usage.Finding{usage.CostlyFeatures{Features: []usage.CostlyFeature{
				{PurposeTotals: usage.PurposeTotals{Purpose: "guess", Cost: 80_000_000}, Share: 800},
				{PurposeTotals: recapAt, Share: 500, Setting: "recaps: off"},
			}}},
		},
		{
			name: "harness calls that aren't features don't count",
			change: func(r *usage.Report) {
				costly := []usage.PurposeTotals{{Purpose: "x", Cost: 300_000_000}}
				r.HarnessCalls = []usage.HarnessCallTotals{
					{Category: usage.ToolCategory, Purposes: costly},
					{Category: usage.MaintenanceCategory, Purposes: costly},
					{Category: usage.UnknownCategory, Purposes: costly},
				}
			},
		},
		{
			name: "half the prompt tokens above 100k, mostly messages",
			change: func(r *usage.Report) {
				r.Context.Above100k = usage.SizeBand{Requests: 4, PromptTokens: 500_000, Share: 5000, Cost: 7}
				r.Context.Compactions.Count = 3
				r.Sessions[0].PeakPromptTokens = new(int64(100_001))
				r.Sessions[1].PeakPromptTokens = new(int64(100_000))
				r.Sessions[2].PeakPromptTokens = nil
			},
			want: []usage.Finding{usage.LongConversations{
				Above100k:     usage.SizeBand{Requests: 4, PromptTokens: 500_000, Share: 5000, Cost: 7},
				MessagesShare: 8000, SessionsAbove100k: 1, Sessions: 10, Compactions: 3, Setting: "compact.at",
			}},
		},
		{
			name:   "just under half the prompt tokens above 100k",
			change: func(r *usage.Report) { r.Context.Above100k.PromptTokens = 499_999 },
		},
		{
			name: "large requests that are mostly tool definitions are overhead, not conversation",
			change: func(r *usage.Report) {
				r.Context.Above100k.PromptTokens = 1_000_000
				r.Context.ToolDefinitions.Tokens = 450_000
				r.Context.Messages.Tokens = 450_000
			},
			want: []usage.Finding{usage.HeavyOverhead{
				Share: 5500, ToolDefinitionsShare: 4500, InstructionsShare: 1000, MeanTokensPerRequest: 5500, RequestsWithBreakdown: 100,
			}},
		},
		{
			name: "a session at 25% of cost",
			change: func(r *usage.Report) {
				r.Sessions[0].Cost = 250_000_000
				r.Sessions[0].CostIncludingSubagents = 900_000_000
			},
			want: []usage.Finding{usage.DominantSessions{Sessions: []usage.DominantSession{
				{Session: usage.Session{ID: "s0"}, Requests: 10, Cost: 250_000_000, Share: 2500},
			}}},
		},
		{
			name: "a session just below 25% of cost, whatever its subagents cost",
			change: func(r *usage.Report) {
				r.Sessions[0].Cost = 249_999_999
				r.Sessions[0].CostIncludingSubagents = 900_000_000
			},
		},
		{
			name: "tool definitions and instructions at 25% of split prompts",
			change: func(r *usage.Report) {
				// Harness calls and unknown requests have no split, so they
				// are not in the denominator.
				r.Context.ToolDefinitions.Tokens = 150_000
				r.Context.Messages.Tokens = 750_000
				r.Context.HarnessCalls.Tokens = 5_000_000
				r.Context.Unknown.Tokens = 250_000
				r.Context.PromptTokens = 6_250_000
			},
			want: []usage.Finding{usage.HeavyOverhead{
				Share: 2500, ToolDefinitionsShare: 1500, InstructionsShare: 1000, MeanTokensPerRequest: 2500, RequestsWithBreakdown: 100,
			}},
		},
		{
			name: "tool definitions and instructions just below 25%",
			change: func(r *usage.Report) {
				r.Context.ToolDefinitions.Tokens = 149_999
				r.Context.Messages.Tokens = 750_001
			},
		},
		{
			name: "a model with 50 requests at 10% failed; others below either limit",
			change: func(r *usage.Report) {
				r.RequestEndReasons = []usage.RequestEndReasonTotals{
					{Model: "acme/a", Reason: usage.FinishedReason, Requests: 30},
					{Model: "acme/a", Reason: usage.RequestedToolsReason, Requests: 15},
					{Model: "acme/a", Reason: usage.FailedReason, Requests: 5},
					{Model: "acme/b", Reason: usage.FailedReason, Requests: 49},
					{Model: "acme/c", Reason: usage.FinishedReason, Requests: 901},
					{Model: "acme/c", Reason: usage.FailedReason, Requests: 99},
					{Model: "acme/c", Reason: usage.InterruptedReason, Requests: 0},
				}
			},
			want: []usage.Finding{usage.FailedRequests{Models: []usage.FailingModel{
				{Model: "acme/a", Failed: 5, Requests: 50, Share: 1000},
			}}},
		},
		{
			name: "interrupted requests did not fail",
			change: func(r *usage.Report) {
				r.RequestEndReasons = []usage.RequestEndReasonTotals{{Model: "acme/a", Reason: usage.InterruptedReason, Requests: 60}}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := quietReport()
			tc.change(r)
			assert.Equal(t, usage.Findings{Found: tc.want}, usage.FindingsOf(r, testSettings))
		})
	}
}

func TestFindingsOfEvidence(t *testing.T) {
	const (
		costly   = usage.CostlyFeaturesKind
		long     = usage.LongConversationsKind
		dominant = usage.DominantSessionsKind
		overhead = usage.HeavyOverheadKind
		failed   = usage.FailedRequestsKind
	)
	sessions := func(n int) usage.EvidenceGap { return usage.EvidenceGap{Reason: usage.TooFewSessions, Needs: n} }
	compositions := usage.EvidenceGap{Reason: usage.TooFewCompositions, Needs: 80}
	cases := []struct {
		name   string
		change func(r *usage.Report)
		want   []usage.Unjudged
	}{
		{
			name:   "no sessions at all",
			change: func(r *usage.Report) { *r = usage.Report{} },
			want: []usage.Unjudged{
				{costly, sessions(5)}, {long, sessions(5)}, {dominant, sessions(10)}, {overhead, sessions(5)},
				{failed, usage.EvidenceGap{Reason: usage.TooFewRequests, Needs: 50}},
			},
		},
		{
			name:   "four sessions",
			change: func(r *usage.Report) { r.Sessions = r.Sessions[:4] },
			want:   []usage.Unjudged{{costly, sessions(5)}, {long, sessions(5)}, {dominant, sessions(10)}, {overhead, sessions(5)}},
		},
		{
			name:   "five sessions are enough except to compare sessions",
			change: func(r *usage.Report) { r.Sessions = r.Sessions[:5] },
			want:   []usage.Unjudged{{dominant, sessions(10)}},
		},
		{
			name:   "nothing has a cost",
			change: func(r *usage.Report) { r.Models[0].Cost = 0 },
			want:   []usage.Unjudged{{costly, usage.EvidenceGap{Reason: usage.NoCost}}, {dominant, usage.EvidenceGap{Reason: usage.NoCost}}},
		},
		{
			name: "80% of prompt tokens have a composition, leaving out harness calls",
			change: func(r *usage.Report) {
				r.Context.Unknown.Tokens = 250_000
				r.Context.HarnessCalls.Tokens = 9_000_000
				r.Context.PromptTokens = 10_250_000
			},
		},
		{
			name: "just below 80% have a composition",
			change: func(r *usage.Report) {
				r.Context.Unknown.Tokens = 250_001
				r.Context.PromptTokens = 1_250_001
			},
			want: []usage.Unjudged{{long, compositions}, {overhead, compositions}},
		},
		{
			name:   "no prompt tokens",
			change: func(r *usage.Report) { r.Context = usage.ContextTotals{} },
			want:   []usage.Unjudged{{long, compositions}, {overhead, compositions}},
		},
		{
			name:   "no model has 50 requests",
			change: func(r *usage.Report) { r.RequestEndReasons[0].Requests = 49 },
			want:   []usage.Unjudged{{failed, usage.EvidenceGap{Reason: usage.TooFewRequests, Needs: 50}}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := quietReport()
			tc.change(r)
			assert.Equal(t, usage.Findings{Unjudged: tc.want}, usage.FindingsOf(r, testSettings))
		})
	}
}

func TestFindingsOfKeepsRuleOrder(t *testing.T) {
	r := quietReport()
	r.HarnessCalls = []usage.HarnessCallTotals{{Category: usage.FeatureCategory, Purposes: []usage.PurposeTotals{{Purpose: "recap", Cost: 500_000_000}}}}
	r.Context.Above100k.PromptTokens = 900_000
	r.Context.ToolDefinitions.Tokens, r.Context.Messages.Tokens = 300_000, 600_000
	r.Sessions[0].Cost = 500_000_000
	r.RequestEndReasons[0].Reason = usage.FailedReason

	var kinds []usage.FindingKind
	for _, finding := range usage.FindingsOf(r, testSettings).Found {
		kinds = append(kinds, finding.Kind())
	}
	assert.Equal(t, []usage.FindingKind{
		usage.CostlyFeaturesKind, usage.LongConversationsKind, usage.DominantSessionsKind,
		usage.HeavyOverheadKind, usage.FailedRequestsKind,
	}, kinds)
}
