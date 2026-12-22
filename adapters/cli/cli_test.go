package cli_test

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/adapters/cli"
	"github.com/nirjan-dev/lucius/domain/usage"
)

// emptyContextJSON is the context section of a report with no requests.
const emptyContextJSON = `"context":{"tool_definitions":{"tokens":0,"share_bps":0,"requests":0},"instructions":{"tokens":0,"share_bps":0,"requests":0},"messages":{"tokens":0,"share_bps":0,"requests":0},"harness_calls":{"tokens":0,"share_bps":0,"requests":0},"unknown":{"tokens":0,"share_bps":0,"requests":0},"prompt_tokens":0,"requests_overestimated":0,"above_100k":{"requests":0,"prompt_tokens":0,"share_bps":0,"cost_usd":0},"above_200k":{"requests":0,"prompt_tokens":0,"share_bps":0,"cost_usd":0},"compactions":{"count":0,"tokens_before":0,"tokens_after":0}}`

const emptySessionGroupsJSON = `"session_groups":{"by_kind":[],"by_agent":[],"by_project":[]}`

// emptyModelsCLIOutput is what report prints when the built report has no
// models and covers all time.
const emptyModelsCLIOutput = `{"models":[],"period":{"from":null,"to":null},` + emptyContextJSON + `,"harness_calls":[],"tools":[],"request_end_reasons":[],"reasoning":[],` + emptySessionGroupsJSON + `,"sessions":[]}` + "\n"

func TestReport(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name    string
		args    []string
		wantErr bool
		wantOut string
	}{
		{"json report", []string{"report", "--local", dir, "--format", "json"}, false, emptyModelsCLIOutput},
		{"--local=dir form, default format", []string{"report", "-local=" + dir}, false, emptyModelsCLIOutput},
		{"missing --local", []string{"report"}, true, ""},
		{"format without a value", []string{"report", "--local", dir, "--format"}, true, ""},
		{"unknown flag", []string{"report", "--local", dir, "--nope"}, true, ""},
		{"--local without a value", []string{"report", "--local", "--format", "json"}, true, ""},
		{"extra argument", []string{"report", "--local", dir, "--format", "json", "extra"}, true, ""},
		{"extra argument before a flag", []string{"report", "--local", dir, "extra", "--format", "json"}, true, ""},
		{"unsupported format", []string{"report", "--local", dir, "--format", "xml"}, true, ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {

			var out bytes.Buffer
			stub := &StubReportBuilder{}
			app := cli.App{BuildReport: stub.BuildReport}
			app.Out = &out

			err := app.Run(tc.args)
			if tc.wantErr {
				assert.Error(t, err)
				assert.Zero(t, stub.Sessions)
			} else {
				assert.NoError(t, err)
			}

			assert.Equal(t, tc.wantOut, out.String())
		})
	}
}

func TestReportSince(t *testing.T) {
	// The clock reads a fraction of a second past 10:30; periods end at
	// 10:30:01, because the CLI rounds up to a whole second.
	now := time.Date(2026, 12, 15, 10, 30, 0, 750_000_000, time.UTC)
	clock := func() time.Time { return now }
	lastPeriod := func(ago time.Duration) usage.Period {
		to := time.Date(2026, 12, 15, 10, 30, 1, 0, time.UTC)
		from := to.Add(-ago)
		return usage.Period{From: &from, To: &to}
	}

	t.Run("a clock on a whole second is not rounded", func(t *testing.T) {
		onTheSecond := time.Date(2026, 12, 15, 10, 30, 0, 0, time.UTC)
		stub := &StubReportBuilder{}
		app := cli.App{Out: &bytes.Buffer{}, BuildReport: stub.BuildReport, Now: func() time.Time { return onTheSecond }}

		assert.NoError(t, app.Run([]string{"report", "--local", t.TempDir(), "--since", "1h"}))
		from := onTheSecond.Add(-time.Hour)
		assert.Equal(t, usage.Period{From: &from, To: &onTheSecond}, stub.Period)
	})

	t.Run("builds the report for the period a listed value names", func(t *testing.T) {
		cases := []struct {
			since []string
			want  usage.Period
		}{
			{nil, usage.Period{}},
			{[]string{"--since", "1h"}, lastPeriod(time.Hour)},
			{[]string{"--since", "24h"}, lastPeriod(24 * time.Hour)},
			{[]string{"--since", "2d"}, lastPeriod(2 * 24 * time.Hour)},
			{[]string{"--since", "3d"}, lastPeriod(3 * 24 * time.Hour)},
			{[]string{"--since", "7d"}, lastPeriod(7 * 24 * time.Hour)},
			{[]string{"--since=14d"}, lastPeriod(14 * 24 * time.Hour)},
			{[]string{"--since", "30d"}, lastPeriod(30 * 24 * time.Hour)},
			{[]string{"--since", "90d"}, lastPeriod(90 * 24 * time.Hour)},
		}
		for _, tc := range cases {
			var out bytes.Buffer
			stub := &StubReportBuilder{}
			app := cli.App{Out: &out, BuildReport: stub.BuildReport, Now: clock}

			err := app.Run(append([]string{"report", "--local", t.TempDir()}, tc.since...))
			assert.NoError(t, err, "%q", tc.since)
			assert.Equal(t, tc.want, stub.Period, "%q", tc.since)
			assert.Equal(t, emptyModelsCLIOutput, out.String(), "%q", tc.since)
		}
	})

	t.Run("rejects any other value without building a report", func(t *testing.T) {
		for _, since := range []string{
			"1y",         // years were left out on purpose
			"12h",        // a well-formed duration that isn't listed
			"1d",         // 24h spelled another way
			"7D",         // values are case-sensitive
			"-7d",        // no negative periods
			"yesterday",  // not a duration
			"7",          // no unit
			"2026-12-01", // dates are out of scope
			"",           // an empty value is not the same as no flag
		} {
			var out bytes.Buffer
			stub := &StubReportBuilder{}
			app := cli.App{Out: &out, BuildReport: stub.BuildReport, Now: clock}

			err := app.Run([]string{"report", "--local", t.TempDir(), "--since=" + since})
			assert.Error(t, err, "%q", since)
			assert.Zero(t, stub.Sessions, "%q", since)
			assert.Equal(t, "", out.String(), "%q", since)
		}
	})
}

func TestReportPrintsTheBuiltReport(t *testing.T) {
	dir := t.TempDir()
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "marker"), nil, 0o600))

	stub := &StubReportBuilder{Report: usage.Report{
		Models: []usage.ModelTotals{{
			Model: "acme/large-1", Requests: 1, Input: 1000, TotalTokens: 1000,
			Cost: 99_650_000, CacheHitRate: 5679,
		}},
	}}

	var out bytes.Buffer
	app := cli.App{Out: &out, BuildReport: stub.BuildReport}

	err := app.Run([]string{"report", "--local", dir})
	assert.NoError(t, err)

	_, err = fs.Stat(stub.Sessions, "marker")
	assert.NoError(t, err)

	assert.Equal(t,
		`{"models":[{"model":"acme/large-1","requests":1,"input_tokens":1000,"output_tokens":0,"cache_read_tokens":0,"cache_write_tokens":0,"total_tokens":1000,"cost_usd":0.09965,"cache_hit_rate_bps":5679}],"period":{"from":null,"to":null},`+emptyContextJSON+`,"harness_calls":[],"tools":[],"request_end_reasons":[],"reasoning":[],`+emptySessionGroupsJSON+`,"sessions":[]}`+"\n",
		out.String())
}

func TestReportPrintsHarnessCalls(t *testing.T) {
	stub := &StubReportBuilder{Report: usage.Report{HarnessCalls: []usage.HarnessCallTotals{
		{
			Category: usage.ToolCategory, Requests: 3, PromptTokens: 1500, Cost: 1_000_001,
			Purposes: []usage.PurposeTotals{
				{Purpose: "web-search", Requests: 2, PromptTokens: 1200, Cost: 1_000_000},
				{Purpose: "find", Requests: 1, PromptTokens: 300, Cost: 1},
			},
		},
		{
			Category: usage.UnknownCategory, Requests: 1, PromptTokens: 40,
			Purposes: []usage.PurposeTotals{
				{Purpose: "(missing)", Requests: 1, PromptTokens: 40},
			},
		},
	}}}
	var out bytes.Buffer
	app := cli.App{Out: &out, BuildReport: stub.BuildReport}

	assert.NoError(t, app.Run([]string{"report", "--local", t.TempDir()}))
	const want = `"harness_calls":[` +
		`{"category":"tool","requests":3,"prompt_tokens":1500,"cost_usd":0.001000001,"purposes":[` +
		`{"purpose":"web-search","requests":2,"prompt_tokens":1200,"cost_usd":0.001},` +
		`{"purpose":"find","requests":1,"prompt_tokens":300,"cost_usd":0.000000001}]},` +
		`{"category":"unknown","requests":1,"prompt_tokens":40,"cost_usd":0,"purposes":[` +
		`{"purpose":"(missing)","requests":1,"prompt_tokens":40,"cost_usd":0}]}]`
	assert.Contains(t, out.String(), want)
}

func TestReportPrintsTools(t *testing.T) {
	stub := &StubReportBuilder{Report: usage.Report{Tools: []usage.ToolTotals{
		{Tool: "read", Calls: 3, Results: 2, KnownOutcomes: 2, Errors: 1, ErrorRate: new(usage.BasisPoints(5000)), MarkedUnhelpful: 1},
		{Tool: "", Calls: 1, Results: 1},
	}}}
	var out bytes.Buffer
	app := cli.App{Out: &out, BuildReport: stub.BuildReport}

	assert.NoError(t, app.Run([]string{"report", "--local", t.TempDir()}))
	const want = `"tools":[` +
		`{"tool":"read","calls":3,"results":2,"known_outcomes":2,"errors":1,"error_rate_bps":5000,"marked_unhelpful":1},` +
		`{"tool":"","calls":1,"results":1,"known_outcomes":0,"errors":0,"error_rate_bps":null,"marked_unhelpful":0}]`
	assert.Contains(t, out.String(), want)
}

func TestReportPrintsRequestEndReasons(t *testing.T) {
	stub := &StubReportBuilder{Report: usage.Report{RequestEndReasons: []usage.RequestEndReasonTotals{
		{Model: "acme/large-1", Reason: usage.RequestedToolsReason, Requests: 2, Share: 6667},
		{Model: "acme/large-1", Reason: usage.InterruptedReason, Requests: 1, Share: 3333},
	}}}
	var out bytes.Buffer
	app := cli.App{Out: &out, BuildReport: stub.BuildReport}

	assert.NoError(t, app.Run([]string{"report", "--local", t.TempDir()}))
	const want = `"request_end_reasons":[` +
		`{"model":"acme/large-1","reason":"requested_tools","requests":2,"share_bps":6667},` +
		`{"model":"acme/large-1","reason":"interrupted","requests":1,"share_bps":3333}]`
	assert.Contains(t, out.String(), want)
}

func TestReportPrintsReasoning(t *testing.T) {
	stub := &StubReportBuilder{Report: usage.Report{Reasoning: []usage.ReasoningTotals{
		{
			Model: "acme/large-1", Effort: "high", Requests: 3, Cost: 5_000_000, CostPerRequest: 1_666_667,
			MeasuredRequests: 2, ReasoningTokens: new(int64(1234)), ReasoningShare: new(usage.BasisPoints(6667)),
		},
		{Model: "acme/large-1", Effort: "unknown", Requests: 1},
		{
			Model: "acme/large-1", Requests: 2, Cost: 600_000, CostPerRequest: 300_000,
			MeasuredRequests: 1, ReasoningTokens: new(int64(0)), ReasoningShare: new(usage.BasisPoints(0)),
		},
	}}}
	var out bytes.Buffer
	app := cli.App{Out: &out, BuildReport: stub.BuildReport}

	assert.NoError(t, app.Run([]string{"report", "--local", t.TempDir()}))
	const want = `"reasoning":[` +
		`{"model":"acme/large-1","effort":"high","requests":3,"cost_usd":0.005,"cost_per_request_usd":0.001666667,"measured_requests":2,"reasoning_tokens":1234,"reasoning_share_bps":6667},` +
		`{"model":"acme/large-1","effort":"unknown","requests":1,"cost_usd":0,"cost_per_request_usd":0,"measured_requests":0,"reasoning_tokens":null,"reasoning_share_bps":null},` +
		`{"model":"acme/large-1","effort":null,"requests":2,"cost_usd":0.0006,"cost_per_request_usd":0.0003,"measured_requests":1,"reasoning_tokens":0,"reasoning_share_bps":0}]`
	assert.Contains(t, out.String(), want)
}

func TestReportPrintsSessionGroups(t *testing.T) {
	stub := &StubReportBuilder{Report: usage.Report{SessionGroups: usage.SessionGroups{
		ByKind: []usage.SessionGroupTotals{
			{
				Name: "subagent", Sessions: 2, Requests: 5, Cost: 1_000_001,
				StartupSessions: 2, StartupPromptTokens: 501, MeanStartupPromptTokens: new(250.5),
			},
			{Name: "main", Sessions: 1, Requests: 1},
		},
		ByAgent: []usage.SessionGroupTotals{
			{
				Name: "CodeScout", Sessions: 1, Requests: 4, Cost: 1_000_000,
				StartupSessions: 1, StartupPromptTokens: 501, MeanStartupPromptTokens: new(501.0),
			},
			{Name: "", Sessions: 1, Requests: 1, Cost: 1, StartupSessions: 1, MeanStartupPromptTokens: new(0.0)},
		},
		ByProject: []usage.SessionGroupTotals{
			{
				Name: "shop", Sessions: 2, Requests: 5, Cost: 1_000_001,
				StartupSessions: 2, StartupPromptTokens: 501, MeanStartupPromptTokens: new(250.5),
				InstructionSamples: 3, MeanInstructionTokens: new(502.0 / 3),
			},
			{Name: "", Sessions: 1, Requests: 1},
			{Name: "blog", Sessions: 1, Requests: 1, InstructionSamples: 1, MeanInstructionTokens: new(0.0)},
		},
	}}}
	var out bytes.Buffer
	app := cli.App{Out: &out, BuildReport: stub.BuildReport}

	assert.NoError(t, app.Run([]string{"report", "--local", t.TempDir(), "--format", "json"}))
	const want = `"session_groups":{"by_kind":[` +
		`{"name":"subagent","sessions":2,"requests":5,"cost_usd":0.001000001,"startup_sessions":2,"startup_prompt_tokens":501,"mean_startup_prompt_tokens":250.5},` +
		`{"name":"main","sessions":1,"requests":1,"cost_usd":0,"startup_sessions":0,"startup_prompt_tokens":0,"mean_startup_prompt_tokens":null}],"by_agent":[` +
		`{"name":"CodeScout","sessions":1,"requests":4,"cost_usd":0.001,"startup_sessions":1,"startup_prompt_tokens":501,"mean_startup_prompt_tokens":501},` +
		`{"name":"","sessions":1,"requests":1,"cost_usd":0.000000001,"startup_sessions":1,"startup_prompt_tokens":0,"mean_startup_prompt_tokens":0}],"by_project":[` +
		`{"name":"shop","sessions":2,"requests":5,"cost_usd":0.001000001,"startup_sessions":2,"startup_prompt_tokens":501,"mean_startup_prompt_tokens":250.5,"instruction_samples":3,"mean_instruction_tokens":167.33333333333334},` +
		`{"name":"","sessions":1,"requests":1,"cost_usd":0,"startup_sessions":0,"startup_prompt_tokens":0,"mean_startup_prompt_tokens":null,"instruction_samples":0,"mean_instruction_tokens":null},` +
		`{"name":"blog","sessions":1,"requests":1,"cost_usd":0,"startup_sessions":0,"startup_prompt_tokens":0,"mean_startup_prompt_tokens":null,"instruction_samples":1,"mean_instruction_tokens":0}]}`
	assert.Contains(t, out.String(), want)
}

func TestReportPrintsSessions(t *testing.T) {
	start := time.Date(2026, time.November, 2, 11, 0, 0, 0, time.FixedZone("UTC+1", 3600))
	stub := &StubReportBuilder{Report: usage.Report{Sessions: []usage.SessionTotals{
		{
			Session:  usage.Session{ID: "main-00000001", Project: "shop", Kind: usage.MainSessionKind, StartedAt: start},
			Requests: 3, TotalTokens: 5270, Cost: 8_012_500, CostIncludingSubagents: 8_012_501,
			MessagesGrowthPerRequest: new(-100.5),
			StartupPromptTokens:      new(int64(1200)), PeakPromptTokens: new(int64(3000)),
		},
		{
			Session: usage.Session{
				ID: "scout-00000002", ParentID: "main-00000001", Project: "shop",
				Kind: usage.SubagentSessionKind, Agent: "CodeScout", StartedAt: start.Add(1250 * time.Millisecond),
			},
			Requests: 1, TotalTokens: 40, Cost: 1, CostIncludingSubagents: 1,
		},
		{
			Session:             usage.Session{ID: "s3", Kind: usage.SubagentSessionKind, StartedAt: start.Add(time.Minute)},
			Requests:            2,
			StartupPromptTokens: new(int64(0)), PeakPromptTokens: new(int64(0)),
			MessagesGrowthPerRequest: new(0.0),
		},
	}}}
	var out bytes.Buffer
	app := cli.App{Out: &out, BuildReport: stub.BuildReport}

	assert.NoError(t, app.Run([]string{"report", "--local", t.TempDir(), "--format", "json"}))
	const want = `"sessions":[` +
		`{"id":"main-00000001","parent_id":null,"project":"shop","kind":"main","agent":"","started_at":"2026-11-02T10:00:00Z","requests":3,"total_tokens":5270,"cost_usd":0.0080125,"cost_including_subagents_usd":0.008012501,"startup_prompt_tokens":1200,"peak_prompt_tokens":3000,"messages_growth_per_request":-100.5},` +
		`{"id":"scout-00000002","parent_id":"main-00000001","project":"shop","kind":"subagent","agent":"CodeScout","started_at":"2026-11-02T10:00:01.25Z","requests":1,"total_tokens":40,"cost_usd":0.000000001,"cost_including_subagents_usd":0.000000001,"startup_prompt_tokens":null,"peak_prompt_tokens":null,"messages_growth_per_request":null},` +
		`{"id":"s3","parent_id":null,"project":"","kind":"subagent","agent":"","started_at":"2026-11-02T10:01:00Z","requests":2,"total_tokens":0,"cost_usd":0,"cost_including_subagents_usd":0,"startup_prompt_tokens":0,"peak_prompt_tokens":0,"messages_growth_per_request":0}]`
	assert.Contains(t, out.String(), want)
}

func TestReportPrintsThePeriodTheReportCovers(t *testing.T) {
	from := time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC)
	to := time.Date(2026, 12, 15, 10, 30, 0, 250_000_000, time.UTC)
	stub := &StubReportBuilder{Report: usage.Report{Period: usage.Period{From: &from, To: &to}}}

	var out bytes.Buffer
	app := cli.App{Out: &out, BuildReport: stub.BuildReport}

	assert.NoError(t, app.Run([]string{"report", "--local", t.TempDir()}))
	// RFC 3339 in UTC, with fractions of a second only when there are any.
	assert.Contains(t, out.String(), `"period":{"from":"2026-12-15T09:30:00Z","to":"2026-12-15T10:30:00.25Z"}`)
}

func TestReportReturnsBuildErrors(t *testing.T) {
	stub := &StubReportBuilder{Err: errors.New("boom")}
	var out bytes.Buffer
	app := cli.App{Out: &out, BuildReport: stub.BuildReport}

	err := app.Run([]string{"report", "--local", t.TempDir()})
	assert.Error(t, err)
	assert.Equal(t, "", out.String())
}

func TestReportPrintsCostInDollars(t *testing.T) {
	cases := []struct {
		cost usage.NanoUSD
		want string
	}{
		{0, `0`},
		{1, `0.000000001`},
		{4_800_000, `0.0048`},
		{1_000_000_000, `1`},
		{1_234_500_000_000, `1234.5`},
	}
	for _, tc := range cases {
		t.Run(tc.want, func(t *testing.T) {
			stub := &StubReportBuilder{Report: usage.Report{Models: []usage.ModelTotals{{Model: "m", Cost: tc.cost}}}}
			var out bytes.Buffer
			app := cli.App{Out: &out, BuildReport: stub.BuildReport}

			assert.NoError(t, app.Run([]string{"report", "--local", t.TempDir()}))
			assert.Contains(t, out.String(), `"cost_usd":`+tc.want+`,`)
		})
	}
}

type StubReportBuilder struct {
	Report   usage.Report
	Err      error
	Sessions fs.FS
	Period   usage.Period
}

func (s *StubReportBuilder) BuildReport(sessions fs.FS, period usage.Period) (usage.Report, error) {
	s.Sessions, s.Period = sessions, period
	return s.Report, s.Err
}

func TestReportPrintsATable(t *testing.T) {
	from := time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC)
	to := time.Date(2026, 12, 15, 10, 30, 1, 0, time.UTC)
	cases := []struct {
		name   string
		report usage.Report
		want   string
	}{
		{
			name: "a report with models, context, size bands, a compaction, harness calls and sessions",
			report: usage.Report{
				Period: usage.Period{From: &from, To: &to},
				Models: []usage.ModelTotals{
					{Model: "acme/large-1", Requests: 5, Input: 12345, Output: 2000, CacheRead: 1234567, CacheWrite: 4000, TotalTokens: 1252912, Cost: 1_234_500_000, CacheHitRate: 9868},
					{Model: "acme/small-1", Requests: 1, Input: 600, Output: 20, TotalTokens: 620, Cost: 700_000},
				},
				Context: usage.ContextTotals{
					ToolDefinitions:       usage.ContextPart{Tokens: 300_000, Share: 2000, Requests: 12},
					Instructions:          usage.ContextPart{Tokens: 225_000, Share: 1500, Requests: 12},
					Messages:              usage.ContextPart{Tokens: 825_000, Share: 5500, Requests: 12},
					HarnessCalls:          usage.ContextPart{Tokens: 150_000, Share: 1000, Requests: 3},
					Unknown:               usage.ContextPart{Requests: 1},
					PromptTokens:          1_500_000,
					RequestsOverestimated: 1,
					Above100k:             usage.SizeBand{Requests: 6, PromptTokens: 900_000, Share: 6000, Cost: 2_500_000_000},
					Above200k:             usage.SizeBand{Requests: 2, PromptTokens: 450_000, Share: 3000, Cost: 1_250_000_000},
					Compactions:           usage.CompactionTotals{Count: 1, TokensBefore: 7400, TokensAfter: 6550},
				},
				HarnessCalls: []usage.HarnessCallTotals{
					{
						Category: usage.FeatureCategory, Requests: 2, PromptTokens: 1_200_000, Cost: 1_234_567_891,
						Purposes: []usage.PurposeTotals{
							{Purpose: "recap", Requests: 1, PromptTokens: 1_100_000, Cost: 1_000_000_000},
							{Purpose: "title", Requests: 1, PromptTokens: 100_000, Cost: 234_567_891},
						},
					},
					{
						Category: usage.ToolCategory, Requests: 1, PromptTokens: 50_000, Cost: 4_800_000,
						Purposes: []usage.PurposeTotals{
							{Purpose: "web-search", Requests: 1, PromptTokens: 50_000, Cost: 4_800_000},
						},
					},
				},
				Tools: []usage.ToolTotals{
					{Tool: "read", Calls: 1234, Results: 1200, KnownOutcomes: 1200, Errors: 400, ErrorRate: new(usage.BasisPoints(3333)), MarkedUnhelpful: 12},
					{Tool: "", Calls: 1, Results: 1},
				},
				RequestEndReasons: []usage.RequestEndReasonTotals{
					{Model: "acme/large-1", Reason: usage.FinishedReason, Requests: 1234, Share: 6170},
					{Model: "acme/large-1", Reason: usage.RequestedToolsReason, Requests: 500, Share: 2500},
					{Model: "acme/large-1", Reason: usage.InterruptedReason, Requests: 150, Share: 750},
					{Model: "acme/large-1", Reason: usage.TokenLimitReason, Requests: 100, Share: 500},
					{Model: "acme/large-1", Reason: usage.FailedReason, Requests: 10, Share: 50},
					{Model: "acme/large-1", Reason: usage.UnknownReason, Requests: 6, Share: 30},
				},
				Reasoning: []usage.ReasoningTotals{
					{
						Model: "acme/large-1", Effort: "high", Requests: 1234, Cost: 1_234_000_000, CostPerRequest: 1_000_000,
						MeasuredRequests: 1000, ReasoningTokens: new(int64(12345)), ReasoningShare: new(usage.BasisPoints(6667)),
					},
					{Model: "acme/large-1", Effort: "unknown", Requests: 1},
					{
						Model: "acme/small-1", Requests: 2, Cost: 600_000, CostPerRequest: 300_000,
						MeasuredRequests: 1, ReasoningTokens: new(int64(0)), ReasoningShare: new(usage.BasisPoints(0)),
					},
				},
				SessionGroups: usage.SessionGroups{
					ByKind: []usage.SessionGroupTotals{
						{
							Name: "subagent", Sessions: 1, Requests: 5, Cost: 1_234_500_000,
							StartupSessions: 1, StartupPromptTokens: 4400, MeanStartupPromptTokens: new(4400.0),
						},
						{Name: "main", Sessions: 1, Requests: 1, Cost: 700_000},
					},
					ByAgent: []usage.SessionGroupTotals{
						{
							Name: "explore", Sessions: 1, Requests: 5, Cost: 1_234_500_000,
							StartupSessions: 1, StartupPromptTokens: 4400, MeanStartupPromptTokens: new(4400.0),
						},
					},
					ByProject: []usage.SessionGroupTotals{
						{
							Name: "shop", Sessions: 2, Requests: 6, Cost: 1_235_200_000,
							StartupSessions: 1, StartupPromptTokens: 4400, MeanStartupPromptTokens: new(4400.0),
							InstructionSamples: 3, MeanInstructionTokens: new(5000.0 / 3),
						},
					},
				},
				// Explore comes first by own cost, even though its parent spent more including subagents.
				Sessions: []usage.SessionTotals{
					{
						Session: usage.Session{
							ID: "00000102", ParentID: "00000101", Project: "shop",
							Kind: usage.SubagentSessionKind, Agent: "explore", StartedAt: from.Add(2 * time.Minute),
						},
						Requests: 5, TotalTokens: 1_252_912, Cost: 1_234_500_000, CostIncludingSubagents: 1_234_500_000,
						StartupPromptTokens: new(int64(4400)), PeakPromptTokens: new(int64(195_100)),
						MessagesGrowthPerRequest: new(-1234.5),
					},
					{
						Session: usage.Session{
							ID: "00000101", Project: "shop", Kind: usage.MainSessionKind,
							StartedAt: time.Date(2026, time.December, 15, 10, 15, 47, 750_000_000, time.FixedZone("UTC+1", 3600)),
						},
						Requests: 1, TotalTokens: 620, Cost: 700_000, CostIncludingSubagents: 1_235_200_000,
					},
				},
			},
			want: `
Period: 2026-12-15 09:30:00 UTC to 2026-12-15 10:30:01 UTC

MODELS
              │          │        │        │     Cache │ Cache │     Total │         │ Cache
 Model        │ Requests │  Input │ Output │      read │ write │    tokens │    Cost │   hit
──────────────┼──────────┼────────┼────────┼───────────┼───────┼───────────┼─────────┼───────
 acme/large-1 │        5 │ 12,345 │  2,000 │ 1,234,567 │ 4,000 │ 1,252,912 │ $1.2345 │ 98.7%
 acme/small-1 │        1 │    600 │     20 │         0 │     0 │       620 │ $0.0007 │  0.0%

CONTEXT: prompt tokens by category
 Category         │    Tokens │ Share │ Requests
──────────────────┼───────────┼───────┼──────────
 Tool definitions │   300,000 │ 20.0% │       12
 Instructions     │   225,000 │ 15.0% │       12
 Messages         │   825,000 │ 55.0% │       12
 Harness calls    │   150,000 │ 10.0% │        3
 Unknown          │         0 │  0.0% │        1
 Prompt           │ 1,500,000 │       │
Tool definitions, instructions and messages are the harness's estimates; prompt is measured.
Overestimated requests: 1

 Prompt size │ Requests │ Prompt tokens │ Share │  Cost
─────────────┼──────────┼───────────────┼───────┼───────
 Above 100k  │        6 │       900,000 │ 60.0% │  $2.5
 Above 200k  │        2 │       450,000 │ 30.0% │ $1.25

Compactions: 1 (7,400 tokens before, 6,550 after, as the harness recorded them)

HARNESS CALLS
 Category │ Purpose    │ Requests │ Prompt tokens │         Cost
──────────┼────────────┼──────────┼───────────────┼──────────────
 feature  │ recap      │        1 │     1,100,000 │           $1
          │ title      │        1 │       100,000 │ $0.234567891
          │ Total      │        2 │     1,200,000 │ $1.234567891
 tool     │ web-search │        1 │        50,000 │      $0.0048
          │ Total      │        1 │        50,000 │      $0.0048

TOOLS
 Tool    │ Calls │ Results │ Known outcomes │ Errors │ Error rate │ Marked unhelpful
─────────┼───────┼─────────┼────────────────┼────────┼────────────┼──────────────────
 read    │ 1,234 │   1,200 │          1,200 │    400 │      33.3% │               12
 Unknown │     1 │       1 │              0 │      0 │          - │                0

HOW ASSISTANT REQUESTS ENDED
 Model        │ How it ended        │ Requests │ Share
──────────────┼─────────────────────┼──────────┼───────
 acme/large-1 │ Finished normally   │    1,234 │ 61.7%
 acme/large-1 │ Requested tools     │      500 │ 25.0%
 acme/large-1 │ Request interrupted │      150 │  7.5%
 acme/large-1 │ Reached token limit │      100 │  5.0%
 acme/large-1 │ Request failed      │       10 │  0.5%
 acme/large-1 │ Reason unavailable  │        6 │  0.3%

REASONING BY MODEL AND EFFORT
              │               │          │         │              │ Measured │ Reasoning │        Share of
 Model        │ Effort        │ Requests │    Cost │ Cost/request │ requests │    tokens │ measured output
──────────────┼───────────────┼──────────┼─────────┼──────────────┼──────────┼───────────┼─────────────────
 acme/large-1 │ high          │    1,234 │  $1.234 │       $0.001 │    1,000 │    12,345 │           66.7%
 acme/large-1 │ Unknown       │        1 │      $0 │           $0 │        0 │         - │               -
 acme/small-1 │ Harness calls │        2 │ $0.0006 │      $0.0003 │        1 │         0 │            0.0%

SESSIONS BY KIND
          │          │          │         │        │ Start-up │ Mean tokens
 Kind     │ Sessions │ Requests │    Cost │ Starts │   tokens │   per start
──────────┼──────────┼──────────┼─────────┼────────┼──────────┼─────────────
 subagent │        1 │        5 │ $1.2345 │      1 │    4,400 │     4,400.0
 main     │        1 │        1 │ $0.0007 │      0 │        0 │           -

SUBAGENTS BY AGENT
         │          │          │         │        │ Start-up │ Mean tokens
 Agent   │ Sessions │ Requests │    Cost │ Starts │   tokens │   per start
─────────┼──────────┼──────────┼─────────┼────────┼──────────┼─────────────
 explore │        1 │        5 │ $1.2345 │      1 │    4,400 │     4,400.0

SESSIONS BY PROJECT
         │          │          │         │        │ Start-up │ Mean tokens │  Prompts │ Mean instruction
 Project │ Sessions │ Requests │    Cost │ Starts │   tokens │   per start │ measured │           tokens
─────────┼──────────┼──────────┼─────────┼────────┼──────────┼─────────────┼──────────┼──────────────────
 shop    │        2 │        6 │ $1.2352 │      1 │    4,400 │     4,400.0 │        3 │          1,666.7

SESSIONS
          │          │         │          │         │                     │          │     Total │         │ Including
 ID       │ Parent   │ Project │ Kind     │ Agent   │ Started UTC         │ Requests │    tokens │    Cost │ subagents
──────────┼──────────┼─────────┼──────────┼─────────┼─────────────────────┼──────────┼───────────┼─────────┼───────────
 00000102 │ 00000101 │ shop    │ subagent │ explore │ 2026-12-15 09:32:00 │        5 │ 1,252,912 │ $1.2345 │   $1.2345
 00000101 │ -        │ shop    │ main     │ -       │ 2026-12-15 09:15:47 │        1 │       620 │ $0.0007 │   $1.2352

SESSION CONTEXT
 ID       │ Start-up prompt tokens │ Peak prompt tokens │ Messages growth/request
──────────┼────────────────────────┼────────────────────┼─────────────────────────
 00000102 │                  4,400 │            195,100 │                -1,234.5
 00000101 │                      - │                  - │                       -
`,
		},
		{
			name:   "an empty all-time report still shows every row",
			report: usage.Report{},
			want: `
Period: all time

MODELS
No requests in this period.

CONTEXT: prompt tokens by category
 Category         │ Tokens │ Share │ Requests
──────────────────┼────────┼───────┼──────────
 Tool definitions │      0 │  0.0% │        0
 Instructions     │      0 │  0.0% │        0
 Messages         │      0 │  0.0% │        0
 Harness calls    │      0 │  0.0% │        0
 Unknown          │      0 │  0.0% │        0
 Prompt           │      0 │       │
Tool definitions, instructions and messages are the harness's estimates; prompt is measured.
Overestimated requests: 0

 Prompt size │ Requests │ Prompt tokens │ Share │ Cost
─────────────┼──────────┼───────────────┼───────┼──────
 Above 100k  │        0 │             0 │  0.0% │   $0
 Above 200k  │        0 │             0 │  0.0% │   $0

Compactions: 0

HARNESS CALLS
No harness calls in this period.

TOOLS
No tool calls in this period.

HOW ASSISTANT REQUESTS ENDED
No assistant requests in this period.

REASONING BY MODEL AND EFFORT
No requests in this period.

SESSIONS BY KIND
No sessions in this period.

SUBAGENTS BY AGENT
No subagents in this period.

SESSIONS BY PROJECT
No sessions in this period.

SESSIONS
No sessions in this period.

SESSION CONTEXT
No sessions in this period.
`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stub := &StubReportBuilder{Report: tc.report}
			var out bytes.Buffer
			app := cli.App{Out: &out, BuildReport: stub.BuildReport}

			assert.NoError(t, app.Run([]string{"report", "--local", t.TempDir(), "--format", "table"}))
			assert.Equal(t, strings.TrimPrefix(tc.want, "\n"), out.String())
		})
	}
}

func TestReportTableKeepsUnnamedGroupsAndZeroSpend(t *testing.T) {
	stub := &StubReportBuilder{Report: usage.Report{SessionGroups: usage.SessionGroups{
		ByKind: []usage.SessionGroupTotals{
			{
				Name: "subagent", Sessions: 1234, Requests: 4321, Cost: 1,
				StartupSessions: 1201, StartupPromptTokens: 1_481_400, MeanStartupPromptTokens: new(1_481_400.0 / 1201),
			},
		},
		ByAgent: []usage.SessionGroupTotals{
			{
				Name: "", Sessions: 1233, Requests: 4320, Cost: 1,
				StartupSessions: 1200, StartupPromptTokens: 1_481_400, MeanStartupPromptTokens: new(1234.5),
			},
			{Name: "review", Sessions: 1, Requests: 1, StartupSessions: 1, MeanStartupPromptTokens: new(0.0)},
		},
		ByProject: []usage.SessionGroupTotals{
			{
				Name: "", Sessions: 1234, Requests: 4321, Cost: 1,
				StartupSessions: 1201, StartupPromptTokens: 1_481_400, MeanStartupPromptTokens: new(1_481_400.0 / 1201),
				InstructionSamples: 2300, MeanInstructionTokens: new(0.0),
			},
			{Name: "shop", Sessions: 1, Requests: 1},
		},
	}}}
	var out bytes.Buffer
	app := cli.App{Out: &out, BuildReport: stub.BuildReport}
	assert.NoError(t, app.Run([]string{"report", "--local", t.TempDir(), "--format", "table"}))
	assert.Contains(t, out.String(), `
SUBAGENTS BY AGENT
         │          │          │              │        │  Start-up │ Mean tokens
 Agent   │ Sessions │ Requests │         Cost │ Starts │    tokens │   per start
─────────┼──────────┼──────────┼──────────────┼────────┼───────────┼─────────────
 Unknown │    1,233 │    4,320 │ $0.000000001 │  1,200 │ 1,481,400 │     1,234.5
 review  │        1 │        1 │           $0 │      1 │         0 │         0.0

SESSIONS BY PROJECT
         │          │          │              │        │  Start-up │ Mean tokens │  Prompts │ Mean instruction
 Project │ Sessions │ Requests │         Cost │ Starts │    tokens │   per start │ measured │           tokens
─────────┼──────────┼──────────┼──────────────┼────────┼───────────┼─────────────┼──────────┼──────────────────
 Unknown │    1,234 │    4,321 │ $0.000000001 │  1,201 │ 1,481,400 │     1,233.5 │    2,300 │              0.0
 shop    │        1 │        1 │           $0 │      0 │         0 │           - │        0 │                -
`)
}

func TestReportTableAlignsAgentNamesByDisplayWidth(t *testing.T) {
	// Four wide characters take eight cells. The accent takes no extra cell.
	stub := &StubReportBuilder{Report: usage.Report{SessionGroups: usage.SessionGroups{
		ByAgent: []usage.SessionGroupTotals{
			{Name: "代码审查", Sessions: 2, Requests: 12},
			{Name: "cafe\u0301", Sessions: 1, Requests: 3},
		},
	}}}
	var out bytes.Buffer
	app := cli.App{Out: &out, BuildReport: stub.BuildReport}
	assert.NoError(t, app.Run([]string{"report", "--local", t.TempDir(), "--format", "table"}))
	assert.Contains(t, out.String(), " 代码审查 │        2 │       12 │")
	assert.Contains(t, out.String(), " cafe\u0301     │        1 │        3 │")
}

func TestReportTableUsesShortestUniqueSessionIDSuffixes(t *testing.T) {
	start := time.Date(2026, time.November, 2, 10, 0, 0, 0, time.UTC)
	// Only the first and the absent parent need ten characters. Two
	// references to the first session must not cause another collision.
	// Both the initial cut and the extension must preserve whole characters.
	const parent = "main-ÄA12345678"
	sessions := []usage.SessionTotals{
		{
			Session:  usage.Session{ID: parent, Project: "shop", Kind: usage.MainSessionKind, StartedAt: start},
			Requests: 4, TotalTokens: 4000, Cost: 4_000_000_000, CostIncludingSubagents: 8_000_000_000,
			PeakPromptTokens:         new(int64(3000)),
			MessagesGrowthPerRequest: new(0.0),
		},
		{
			Session: usage.Session{
				ID: "job-Z12345678", ParentID: parent, Project: "shop",
				Kind: usage.SubagentSessionKind, Agent: "review", StartedAt: start.Add(time.Minute),
			},
			Requests: 3, TotalTokens: 3000, Cost: 3_000_000_000, CostIncludingSubagents: 3_000_000_000,
		},
		{
			Session: usage.Session{
				ID: "job-é7654321", ParentID: "absent-BA12345678", Project: "shop",
				Kind: usage.SubagentSessionKind, Agent: "explore", StartedAt: start.Add(2 * time.Minute),
			},
			Requests: 2, TotalTokens: 2000, Cost: 2_000_000_000, CostIncludingSubagents: 2_000_000_000,
		},
		{
			Session: usage.Session{
				ID: "12345678", ParentID: parent, Project: "shop",
				Kind: usage.SubagentSessionKind, Agent: "check", StartedAt: start.Add(3 * time.Minute),
			},
			Requests: 1, TotalTokens: 1000, Cost: 1_000_000_000, CostIncludingSubagents: 1_000_000_000,
		},
	}
	assertSessionsTable(t, sessions, `
SESSIONS
            │            │         │          │         │                     │          │  Total │      │ Including
 ID         │ Parent     │ Project │ Kind     │ Agent   │ Started UTC         │ Requests │ tokens │ Cost │ subagents
────────────┼────────────┼─────────┼──────────┼─────────┼─────────────────────┼──────────┼────────┼──────┼───────────
 ÄA12345678 │ -          │ shop    │ main     │ -       │ 2026-11-02 10:00:00 │        4 │  4,000 │   $4 │        $8
 Z12345678  │ ÄA12345678 │ shop    │ subagent │ review  │ 2026-11-02 10:01:00 │        3 │  3,000 │   $3 │        $3
 é7654321   │ BA12345678 │ shop    │ subagent │ explore │ 2026-11-02 10:02:00 │        2 │  2,000 │   $2 │        $2
 12345678   │ ÄA12345678 │ shop    │ subagent │ check   │ 2026-11-02 10:03:00 │        1 │  1,000 │   $1 │        $1

SESSION CONTEXT
 ID         │ Start-up prompt tokens │ Peak prompt tokens │ Messages growth/request
────────────┼────────────────────────┼────────────────────┼─────────────────────────
 ÄA12345678 │                      - │              3,000 │                     0.0
 Z12345678  │                      - │                  - │                       -
 é7654321   │                      - │                  - │                       -
 12345678   │                      - │                  - │                       -
`)
}

func TestReportTableDistinguishesMissingSessionDetailsFromInapplicableOnes(t *testing.T) {
	start := time.Date(2026, time.November, 2, 10, 0, 0, 0, time.UTC)
	sessions := []usage.SessionTotals{
		{
			Session:  usage.Session{ID: "s1", Kind: usage.MainSessionKind, StartedAt: start},
			Requests: 1234, TotalTokens: 4321, Cost: 1_234_567_891, CostIncludingSubagents: 1_234_567_892,
			PeakPromptTokens: new(int64(100)), MessagesGrowthPerRequest: new(8.0 / 3),
		},
		{
			Session: usage.Session{
				ID: "s2", Project: "shop", Kind: usage.SubagentSessionKind,
				Agent: "review", StartedAt: start.Add(time.Minute),
			},
			Requests: 1, TotalTokens: 120, Cost: 100_000, CostIncludingSubagents: 100_000,
		},
		// One nano-dollar reaches both ancestors, even though s3 spent nothing itself.
		{
			Session: usage.Session{
				ID: "s4", ParentID: "s3", Project: "shop", Kind: usage.SubagentSessionKind,
				Agent: "check", StartedAt: start.Add(3 * time.Minute),
			},
			Requests: 1, TotalTokens: 21, Cost: 1, CostIncludingSubagents: 1,
		},
		{
			Session: usage.Session{
				ID: "s3", ParentID: "s1", Project: "shop", Kind: usage.SubagentSessionKind,
				StartedAt: start.Add(2 * time.Minute),
			},
			Requests: 1, CostIncludingSubagents: 1,
			StartupPromptTokens: new(int64(0)), PeakPromptTokens: new(int64(0)),
		},
	}
	assertSessionsTable(t, sessions, `
SESSIONS
    │         │         │          │         │                     │          │  Total │              │    Including
 ID │ Parent  │ Project │ Kind     │ Agent   │ Started UTC         │ Requests │ tokens │         Cost │    subagents
────┼─────────┼─────────┼──────────┼─────────┼─────────────────────┼──────────┼────────┼──────────────┼──────────────
 s1 │ -       │ Unknown │ main     │ -       │ 2026-11-02 10:00:00 │    1,234 │  4,321 │ $1.234567891 │ $1.234567892
 s2 │ Unknown │ shop    │ subagent │ review  │ 2026-11-02 10:01:00 │        1 │    120 │      $0.0001 │      $0.0001
 s4 │ s3      │ shop    │ subagent │ check   │ 2026-11-02 10:03:00 │        1 │     21 │ $0.000000001 │ $0.000000001
 s3 │ s1      │ shop    │ subagent │ Unknown │ 2026-11-02 10:02:00 │        1 │      0 │           $0 │ $0.000000001

SESSION CONTEXT
 ID │ Start-up prompt tokens │ Peak prompt tokens │ Messages growth/request
────┼────────────────────────┼────────────────────┼─────────────────────────
 s1 │                      - │                100 │                     2.7
 s2 │                      - │                  - │                       -
 s4 │                      - │                  - │                       -
 s3 │                      0 │                  0 │                       -
`)
}

func assertSessionsTable(t *testing.T, sessions []usage.SessionTotals, want string) {
	t.Helper()
	stub := &StubReportBuilder{Report: usage.Report{Sessions: sessions}}
	var out bytes.Buffer
	app := cli.App{Out: &out, BuildReport: stub.BuildReport}
	assert.NoError(t, app.Run([]string{"report", "--local", t.TempDir(), "--format", "table"}))
	report := out.String()
	start := strings.Index(report, "\nSESSIONS\n")
	assert.True(t, start >= 0, "missing SESSIONS section")
	assert.Equal(t, want, report[start:])
}

func TestReportTableGroupsNegativeTokens(t *testing.T) {
	// Messages goes negative when overestimated requests outweigh the rest.
	stub := &StubReportBuilder{Report: usage.Report{Context: usage.ContextTotals{
		Messages: usage.ContextPart{Tokens: -1250, Requests: 1},
	}}}
	var out bytes.Buffer
	app := cli.App{Out: &out, BuildReport: stub.BuildReport}

	assert.NoError(t, app.Run([]string{"report", "--local", t.TempDir(), "--format", "table"}))
	assert.Contains(t, out.String(), " Messages         │ -1,250 │  0.0% │        1\n")
}
