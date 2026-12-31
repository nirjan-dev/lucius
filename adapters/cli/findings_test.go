package cli_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/adapters/cli"
	"github.com/nirjan-dev/lucius/domain/usage"
)

var everyFinding = usage.Findings{
	Found: []usage.Finding{
		usage.CostlyFeatures{Features: []usage.CostlyFeature{
			{PurposeTotals: usage.PurposeTotals{Purpose: "guess", Requests: 1200, Cost: 1_234_565_000_000}, Share: 1840, Setting: "guess: off"},
			{PurposeTotals: usage.PurposeTotals{Purpose: "title", Requests: 1, Cost: 9_999_999}, Share: 500},
		}},
		usage.LongConversations{
			Above100k:     usage.SizeBand{Requests: 320, Share: 6210},
			MessagesShare: 7050, SessionsAbove100k: 6, Sessions: 14, Compactions: 1, Setting: "compact.at",
		},
		usage.DominantSessions{Sessions: []usage.DominantSession{{
			Session:  usage.Session{ID: "019a4b10-0000-7000-8000-000000000101", Kind: usage.MainSessionKind, Project: "shop"},
			Requests: 1410, Cost: 41_994_999_999, Share: 3300,
		}}},
		usage.HeavyOverhead{Share: 3000, ToolDefinitionsShare: 1000, InstructionsShare: 2000, MeanTokensPerRequest: 12500, RequestsWithBreakdown: 1640},
		usage.FailedRequests{Models: []usage.FailingModel{{Model: "acme/large-1", Failed: 12, Requests: 96, Share: 1250}}},
	},
}

const everyFindingText = `FINDINGS
Background features take 23.4% of cost.
  - guess: 1,200 requests, $1,234.57, 18.4% of cost
  - title: 1 request, under $0.01, 5.0% of cost
  Try: Turn off the ones you rarely use: guess: off.
  Limits: Lucius can't see how useful a feature is to you. Costs are API-equivalent, not your bill.

Long conversations fill most of your context.
  - 62.1% of prompt tokens are in 320 requests above 100k tokens
  - Messages are 70.5% of prompts
  - 6 of 14 sessions went above 100k; 1 compaction
  Try: Compact earlier with compact.at, then compare the next period.
  Limits: This shows size, not worse results. Compacting loses detail, and cached tokens are cheap, so it may save little.

One session takes a large share of cost.
  - 00000101 (main, shop): 1,410 requests, $41.99, 33.0% of cost
  Try: Give each task its own session.
  Limits: One long task can be a good reason for a long session. Subagent costs are left out. Costs are API-equivalent, not your bill.

Tool definitions and instructions fill 30.0% of your prompts.
  - Tool definitions: 10.0%; instructions: 20.0%
  - Mean of 12,500 tokens in each of 1,640 requests
  Try: Review which tools are enabled, and shorten instruction files.
  Limits: Both parts are the harness's estimates, and Lucius can't size a single tool or file.

Requests to these models often fail.
  - acme/large-1: 12 of 96 requests failed (12.5%)
  Try: Check the model's access, limits and provider status.
  Limits: Lucius doesn't know why a request failed.
`

func runApp(t *testing.T, report usage.Report, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	app := cli.App{Out: &out, BuildReport: (&StubReportBuilder{Report: report}).BuildReport}
	assert.NoError(t, app.Run(append(args, "--local", t.TempDir())))
	return out.String()
}

func TestFindingsPrintsText(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name   string
		report usage.Report
		want   string
	}{
		{"every finding", usage.Report{Period: usage.Period{From: &from}, Findings: everyFinding}, "Period: 2026-12-01 00:00:00 UTC to now\n\n" + everyFindingText},
		{"nothing found", usage.Report{}, "Period: all time\n\nFINDINGS\nNothing found.\n"},
		{
			"not enough evidence",
			usage.Report{Findings: usage.Findings{Unjudged: []usage.Unjudged{
				{Kind: usage.CostlyFeaturesKind, Gap: usage.EvidenceGap{Reason: usage.NoCost}},
				{Kind: usage.LongConversationsKind, Gap: usage.EvidenceGap{Reason: usage.TooFewCompositions, Needs: 80}},
				{Kind: usage.DominantSessionsKind, Gap: usage.EvidenceGap{Reason: usage.TooFewSessions, Needs: 10}},
				{Kind: usage.HeavyOverheadKind, Gap: usage.EvidenceGap{Reason: usage.TooFewSessions, Needs: 5}},
				{Kind: usage.FailedRequestsKind, Gap: usage.EvidenceGap{Reason: usage.TooFewRequests, Needs: 50}},
			}}},
			`Period: all time

FINDINGS
No findings, but the checks below lacked the evidence to judge.

NOT ENOUGH EVIDENCE
  - Costly background features: no request has a cost
  - Long conversations: needs a context breakdown for at least 80% of prompt tokens
  - One session dominates: needs at least 10 sessions
  - Heavy fixed overhead: needs at least 5 sessions
  - Many failed requests: needs a model with at least 50 requests
`,
		},
		{
			"several sessions, and no known settings",
			usage.Report{Findings: usage.Findings{Found: []usage.Finding{
				usage.CostlyFeatures{Features: []usage.CostlyFeature{{PurposeTotals: usage.PurposeTotals{Purpose: "title", Requests: 2, Cost: 10_000_000}, Share: 500}}},
				usage.DominantSessions{Sessions: []usage.DominantSession{
					{Session: usage.Session{ID: "s1", Kind: usage.MainSessionKind}, Requests: 1, Cost: 1_000_000_000, Share: 5000},
					{Session: usage.Session{ID: "s2", Kind: usage.SubagentSessionKind, Project: "blog"}, Requests: 2, Cost: 500_000_000, Share: 2500},
				}},
			}}},
			`Period: all time

FINDINGS
Background features take 5.0% of cost.
  - title: 2 requests, $0.01, 5.0% of cost
  Try: Turn off the ones you rarely use.
  Limits: Lucius can't see how useful a feature is to you. Costs are API-equivalent, not your bill.

2 sessions each take a large share of cost.
  - s1 (main, unknown project): 1 request, $1.00, 50.0% of cost
  - s2 (subagent, blog): 2 requests, $0.50, 25.0% of cost
  Try: Give each task its own session.
  Limits: One long task can be a good reason for a long session. Subagent costs are left out. Costs are API-equivalent, not your bill.
`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, runApp(t, tc.report, "findings", "--format", "table"))
		})
	}
}

func TestFindingsPrintsJSON(t *testing.T) {
	report := usage.Report{Findings: usage.Findings{
		Found:    []usage.Finding{everyFinding.Found[4]},
		Unjudged: []usage.Unjudged{{Kind: usage.DominantSessionsKind, Gap: usage.EvidenceGap{Reason: usage.TooFewSessions, Needs: 10}}},
	}}
	want := `{"period":{"from":null,"to":null},"findings":[{"kind":"failed_requests","claim":"Requests to these models often fail.","evidence":["acme/large-1: 12 of 96 requests failed (12.5%)"],"try":"Check the model's access, limits and provider status.","limits":"Lucius doesn't know why a request failed."}],"not_enough_evidence":[{"kind":"dominant_sessions","reason":"needs at least 10 sessions"}]}` + "\n"
	assert.Equal(t, want, runApp(t, report, "findings"))
	assert.Equal(t, `{"period":{"from":null,"to":null},"findings":[],"not_enough_evidence":[]}`+"\n", runApp(t, usage.Report{}, "findings"))
}

func TestReportShowsFindingsOnlyWhenAsked(t *testing.T) {
	with := usage.Report{Findings: everyFinding}

	for _, format := range []string{"json", "table"} {
		assert.Equal(t, runApp(t, usage.Report{}, "report", "--format", format), runApp(t, with, "report", "--format", format), format)
	}

	table := runApp(t, with, "report", "--format", "table", "--with-findings")
	plain := runApp(t, with, "report", "--format", "table")
	assert.Equal(t, strings.Replace(plain, "MODELS\n", everyFindingText+"\nMODELS\n", 1), table)

	var both, report, findings map[string]json.RawMessage
	assert.NoError(t, json.Unmarshal([]byte(runApp(t, with, "report", "--with-findings")), &both))
	assert.NoError(t, json.Unmarshal([]byte(runApp(t, with, "report")), &report))
	assert.NoError(t, json.Unmarshal([]byte(runApp(t, with, "findings")), &findings))
	for key, value := range findings {
		report[key] = value
	}
	assert.Equal(t, report, both)
}

func TestFindingsRejectsBadArguments(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{
		{"findings"},
		{"findings", "--local", dir, "--format", "xml"},
		{"findings", "--local", dir, "--since", "12h"},
		{"findings", "--local", dir, "extra"},
		{"findings", "--local", dir, "--with-findings"}, // only the report needs it
	} {
		var out bytes.Buffer
		stub := &StubReportBuilder{}
		app := cli.App{Out: &out, BuildReport: stub.BuildReport}
		err := app.Run(args)
		assert.Error(t, err, "%q", args)
		assert.HasPrefix(t, err.Error(), "findings: ")
		assert.Zero(t, stub.Sessions, "%q", args)
		assert.Equal(t, "", out.String(), "%q", args)
	}
}
