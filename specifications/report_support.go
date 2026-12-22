package specifications

import (
	"embed"
	"io/fs"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/usage"
)

// Test data and assertions for ReportSpecification, kept apart so report.go
// reads as the specification alone.

//go:embed testdata
var testdata embed.FS

// Reports are ordered by cost, then total tokens, then model name.

var everyRequest = []usage.ModelTotals{
	{
		Model: "acme/large-1", Requests: 5, // one aborted, with no usage
		Input: 5300, Output: 1350, CacheRead: 13800, CacheWrite: 5200, TotalTokens: 25650,
		Cost:         99_650_000, // $0.09965
		CacheHitRate: 5679,       // 13800 / 24300 = 56.790…%
	},
	{
		Model: "acme/medium-1", Requests: 3,
		Input: 3300, Output: 950, CacheRead: 5500, CacheWrite: 13800, TotalTokens: 23550,
		Cost:         51_700_000, // $0.0517
		CacheHitRate: 2434,       // 5500 / 22600 = 24.336…%, rounded up
	},
	{
		Model: "acme/small-1", Requests: 3,
		Input: 4100, Output: 140, CacheRead: 0, CacheWrite: 0, TotalTokens: 4240,
		Cost:         4_800_000, // $0.0048
		CacheHitRate: 0,
	},
}

// The blog session's main request and its title harness call; medium-1 was
// only used in shop, so it has no row.
var blogRequestsOnly = []usage.ModelTotals{
	{
		Model: "acme/large-1", Requests: 1,
		Input: 2000, Output: 600, CacheRead: 0, CacheWrite: 4000, TotalTokens: 6600,
		Cost:         50_000_000, // $0.05
		CacheHitRate: 0,          // no cache reads
	},
	{
		Model: "acme/small-1", Requests: 1,
		Input: 500, Output: 20, CacheRead: 0, CacheWrite: 0, TotalTokens: 520,
		Cost:         600_000, // $0.0006
		CacheHitRate: 0,
	},
}

// The context section puts every prompt token into one of five categories,
// which add up to the prompt tokens in the models section. Shares use largest
// remainder: each share is rounded down, then the leftover basis points go to
// the categories with the largest remainders, so the five add up to 10000.

// Seven requests have a composition: four in shop's main session, two in its
// Explore subagent and one in blog. None is overestimated.
var everyRequestContext = usage.ContextTotals{
	ToolDefinitions: usage.ContextPart{Tokens: 16000, Share: 3137, Requests: 7}, // 16000 / 51000 = 31.372…%
	Instructions:    usage.ContextPart{Tokens: 14500, Share: 2843, Requests: 7}, // 28.431…%
	Messages:        usage.ContextPart{Tokens: 16400, Share: 3216, Requests: 7}, // 32.156…%, plus a leftover basis point
	// shop's title (600) and recap (3000), and blog's title (500)
	HarnessCalls: usage.ContextPart{Tokens: 4100, Share: 804, Requests: 3}, // 8.039…%, plus a leftover basis point
	// shop's aborted large-1 request, which had no usage
	Unknown:      usage.ContextPart{Tokens: 0, Share: 0, Requests: 1},
	PromptTokens: 51000,
	// in the Explore subagent, as omp recorded it
	Compactions: usage.CompactionTotals{Count: 1, TokensBefore: 7400, TokensAfter: 6550},
}

// The blog session's request and its title harness call.
var blogRequestsOnlyContext = usage.ContextTotals{
	ToolDefinitions: usage.ContextPart{Tokens: 2000, Share: 3077, Requests: 1}, // 2000 / 6500 = 30.769…%, plus a leftover basis point
	Instructions:    usage.ContextPart{Tokens: 1500, Share: 2308, Requests: 1}, // 23.076…%, plus a leftover basis point
	Messages:        usage.ContextPart{Tokens: 2500, Share: 3846, Requests: 1}, // 38.461…%
	HarnessCalls:    usage.ContextPart{Tokens: 500, Share: 769, Requests: 1},   // 7.692…%
	PromptTokens:    6500,
}

// The recap in shop costs more than both titles together, so it comes first.
var everyHarnessCall = []usage.HarnessCallTotals{
	{
		Category: usage.FeatureCategory, Requests: 3, PromptTokens: 4100, Cost: 4_800_000,
		Purposes: []usage.PurposeTotals{
			{Purpose: "recap", Requests: 1, PromptTokens: 3000, Cost: 3_500_000},
			{Purpose: "title", Requests: 2, PromptTokens: 1100, Cost: 1_300_000},
		},
	},
}

var blogHarnessCallsOnly = []usage.HarnessCallTotals{
	{
		Category: usage.FeatureCategory, Requests: 1, PromptTokens: 500, Cost: 600_000,
		Purposes: []usage.PurposeTotals{
			{Purpose: "title", Requests: 1, PromptTokens: 500, Cost: 600_000},
		},
	},
}

// One read failed, one succeeded and one never returned a result.
// Only blog's search was marked unhelpful. The skill returned a result
// without saying whether it failed.
var everyTool = []usage.ToolTotals{
	{Tool: "read", Calls: 3, Results: 2, KnownOutcomes: 2, Errors: 1, ErrorRate: new(usage.BasisPoints(5000))},
	{Tool: "grep", Calls: 2, Results: 2, KnownOutcomes: 2, ErrorRate: new(usage.BasisPoints(0)), MarkedUnhelpful: 1},
	{Tool: "mcp__price_catalog_lookup", Calls: 1, Results: 1, KnownOutcomes: 1, ErrorRate: new(usage.BasisPoints(0))},
	{Tool: "skill", Calls: 1, Results: 1},
	{Tool: "task", Calls: 1, Results: 1, KnownOutcomes: 1, ErrorRate: new(usage.BasisPoints(0))},
}

var blogToolsOnly = []usage.ToolTotals{
	{Tool: "read", Calls: 3, Results: 2, KnownOutcomes: 2, Errors: 1, ErrorRate: new(usage.BasisPoints(5000))},
	{Tool: "grep", Calls: 1, Results: 1, KnownOutcomes: 1, ErrorRate: new(usage.BasisPoints(0)), MarkedUnhelpful: 1},
}

// Eight assistant requests, including the abort and both Explore replies.
// The two titles and the recap are harness calls, not assistant replies.
// Each model has its own denominator: five requests for large-1, three for medium-1.
var everyRequestEndReason = []usage.RequestEndReasonTotals{
	{Model: "acme/large-1", Reason: "finished", Requests: 2, Share: 4000},
	{Model: "acme/large-1", Reason: "requested_tools", Requests: 2, Share: 4000},
	{Model: "acme/large-1", Reason: "interrupted", Requests: 1, Share: 2000},
	{Model: "acme/medium-1", Reason: "finished", Requests: 2, Share: 6667},
	{Model: "acme/medium-1", Reason: "requested_tools", Requests: 1, Share: 3333},
}

var blogRequestEndReasonsOnly = []usage.RequestEndReasonTotals{
	{Model: "acme/large-1", Reason: "requested_tools", Requests: 1, Share: 10000},
}

// Shop keeps medium effort across a model change. Its interrupted request
// still counts. Explore has no recorded effort; the titles and recap are
// harness calls, not assistant requests with an unknown effort.
// Shop's two measured large requests used 0 and 120 reasoning tokens
// out of 200 and 300 output tokens. The other 250 output tokens have no split.
var everyReasoningEffort = []usage.ReasoningTotals{
	{
		Model: "acme/large-1", Effort: "medium", Requests: 4, Cost: 49_650_000, CostPerRequest: 12_412_500,
		MeasuredRequests: 2, ReasoningTokens: new(int64(120)), ReasoningShare: new(usage.BasisPoints(2400)),
	},
	{
		Model: "acme/large-1", Effort: "high", Requests: 1, Cost: 50_000_000, CostPerRequest: 50_000_000,
		MeasuredRequests: 1, ReasoningTokens: new(int64(400)), ReasoningShare: new(usage.BasisPoints(6667)),
	},
	{Model: "acme/medium-1", Effort: "medium", Requests: 1, Cost: 26_000_000, CostPerRequest: 26_000_000},
	{Model: "acme/medium-1", Effort: "unknown", Requests: 2, Cost: 25_700_000, CostPerRequest: 12_850_000},
	{
		Model: "acme/small-1", Requests: 3, Cost: 4_800_000, CostPerRequest: 1_600_000,
		MeasuredRequests: 2, ReasoningTokens: new(int64(30)), ReasoningShare: new(usage.BasisPoints(2500)),
	},
}

var blogReasoningOnly = []usage.ReasoningTotals{
	{
		Model: "acme/large-1", Effort: "high", Requests: 1, Cost: 50_000_000, CostPerRequest: 50_000_000,
		MeasuredRequests: 1, ReasoningTokens: new(int64(400)), ReasoningShare: new(usage.BasisPoints(6667)),
	},
	{
		Model: "acme/small-1", Requests: 1, Cost: 600_000, CostPerRequest: 600_000,
		MeasuredRequests: 1, ReasoningTokens: new(int64(0)), ReasoningShare: new(usage.BasisPoints(0)),
	},
}

// Explore's work belongs to shop, but not to the main sessions' spend.
var everySessionGroup = usage.SessionGroups{
	ByKind: []usage.SessionGroupTotals{
		{
			Name: "main", Sessions: 2, Requests: 9, Cost: 130_450_000,
			StartupSessions: 2, StartupPromptTokens: 10_400, MeanStartupPromptTokens: new(5200.0),
		},
		{
			Name: "subagent", Sessions: 1, Requests: 2, Cost: 25_700_000,
			StartupSessions: 1, StartupPromptTokens: 7000, MeanStartupPromptTokens: new(7000.0),
		},
	},
	ByAgent: []usage.SessionGroupTotals{
		{
			Name: "explore", Sessions: 1, Requests: 2, Cost: 25_700_000,
			StartupSessions: 1, StartupPromptTokens: 7000, MeanStartupPromptTokens: new(7000.0),
		},
	},
	ByProject: []usage.SessionGroupTotals{
		{
			Name: "shop", Sessions: 2, Requests: 9, Cost: 105_550_000,
			StartupSessions: 2, StartupPromptTokens: 11_400, MeanStartupPromptTokens: new(5700.0),
			// Three main prompts at 1500 tokens and one delegated prompt at 3500.
			// The aborted reply has no estimate; later replies reuse earlier estimates.
			InstructionSamples: 4, MeanInstructionTokens: new(2000.0),
		},
		blogGroup,
	},
}

var blogGroup = usage.SessionGroupTotals{
	Name: "blog", Sessions: 1, Requests: 2, Cost: 50_600_000,
	StartupSessions: 1, StartupPromptTokens: 6000, MeanStartupPromptTokens: new(6000.0),
	InstructionSamples: 1, MeanInstructionTokens: new(1500.0),
}

var blogSessionGroupsOnly = usage.SessionGroups{
	ByKind: []usage.SessionGroupTotals{
		{
			Name: "main", Sessions: 1, Requests: 2, Cost: 50_600_000,
			StartupSessions: 1, StartupPromptTokens: 6000, MeanStartupPromptTokens: new(6000.0),
		},
	},
	ByAgent:   []usage.SessionGroupTotals{},
	ByProject: []usage.SessionGroupTotals{blogGroup},
}

const shopSessionID = "019a4b10-0000-7000-8000-000000000101"

var blogSession = usage.SessionTotals{
	Session: usage.Session{
		ID:        "019a4b10-0000-7000-8000-000000000103",
		Project:   "blog",
		Kind:      usage.MainSessionKind,
		StartedAt: time.Date(2026, time.November, 3, 9, 0, 0, 0, time.UTC),
	},
	Requests: 2, TotalTokens: 7120, Cost: 50_600_000,
	CostIncludingSubagents: 50_600_000,
	StartupPromptTokens:    new(int64(6000)), PeakPromptTokens: new(int64(6000)),
}

// Sessions are ordered by their own cost. Shop's main session counts its
// aborted request and both harness calls. Only its cost including subagents
// also counts the explore subagent's work.
var everySession = []usage.SessionTotals{
	{
		Session: usage.Session{
			ID:        shopSessionID,
			Project:   "shop",
			Kind:      usage.MainSessionKind,
			StartedAt: time.Date(2026, time.November, 2, 10, 0, 0, 0, time.UTC),
		},
		Requests: 7, TotalTokens: 32170, Cost: 79_850_000,
		CostIncludingSubagents: 105_550_000,
		StartupPromptTokens:    new(int64(4400)), PeakPromptTokens: new(int64(9000)),
		// Messages: 900, 2,900, 4,000, then an abort breaks the sequence before 5,500.
		MessagesGrowthPerRequest: new(1550.0),
	},
	blogSession,
	{
		Session: usage.Session{
			ID:        "019a4b10-0000-7000-8000-000000000102",
			ParentID:  shopSessionID,
			Project:   "shop",
			Kind:      usage.SubagentSessionKind,
			Agent:     "explore",
			StartedAt: time.Date(2026, time.November, 2, 10, 1, 21, 0, time.UTC),
		},
		Requests: 2, TotalTokens: 14150, Cost: 25_700_000,
		CostIncludingSubagents: 25_700_000,
		StartupPromptTokens:    new(int64(7000)), PeakPromptTokens: new(int64(7000)),
		MessagesGrowthPerRequest: nil, // a compaction separates the two replies
	},
}

var blogSessionOnly = []usage.SessionTotals{blogSession}

func happyPathSessions(t *testing.T) fs.FS {
	t.Helper()
	sessions, err := fs.Sub(testdata, "testdata/omp/happy-path/sessions")
	assert.NoError(t, err)
	return sessions
}

func assertPeriodHasNoStartOrEnd(t *testing.T, period usage.Period) {
	t.Helper()
	assert.Zero(t, period.From, "period start")
	assert.Zero(t, period.To, "period end")
}

// nowTolerance is how far a report's "now" may lie from the test's: the report
// takes its own reading of the clock while it runs, and may round it.
const nowTolerance = 10 * time.Second

func assertSessions(t *testing.T, want, got []usage.SessionTotals) {
	t.Helper()
	assert.Equal(t, len(want), len(got), "number of sessions")

	// Ship moves every time together so blog's title call finishes now.
	// Allow clock skew only on that shift; the gaps between starts are exact.
	shift := got[0].Session.StartedAt.Sub(want[0].Session.StartedAt)
	newest := time.Date(2026, time.November, 3, 9, 0, 41, 0, time.UTC).Add(shift)
	assert.True(t, time.Since(newest).Abs() <= nowTolerance, "session starts put the newest request at %s, not now", newest)

	for i, session := range want {
		session.Session.StartedAt = session.Session.StartedAt.Add(shift)
		assert.Equal(t, session, got[i])
	}
}

func assertPeriodStartsAgoAndEndsNow(t *testing.T, ago time.Duration, period usage.Period) {
	t.Helper()
	assert.NotZero(t, period.To, "period end")
	assert.NotZero(t, period.From, "period start")

	end, start := *period.To, *period.From
	assert.True(t, time.Since(end).Abs() <= nowTolerance, "period end %s is not now", end)
	assert.Equal(t, ago, end.Sub(start), "period from %s to %s", start, end)
}
