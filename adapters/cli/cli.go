// Package cli is the lucius command line, and the driver that runs it from
// acceptance tests.
package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/nirjan-dev/lucius/domain/usage"
)

type App struct {
	Out         io.Writer
	Version     string
	BuildReport func(sessions fs.FS, period usage.Period) (usage.Report, error)
	// Now is the clock --since counts back from.
	Now func() time.Time
}

// sincePeriods are the values --since accepts, in the order help lists them.
var sincePeriods = []struct {
	value  string
	period time.Duration
}{
	{"1h", time.Hour},
	{"24h", 24 * time.Hour},
	{"2d", 2 * 24 * time.Hour},
	{"3d", 3 * 24 * time.Hour},
	{"7d", 7 * 24 * time.Hour},
	{"14d", 14 * 24 * time.Hour},
	{"30d", 30 * 24 * time.Hour},
	{"90d", 90 * 24 * time.Hour},
}

// sinceChoices lists the values --since accepts, for help and errors.
func sinceChoices() string {
	values := make([]string, len(sincePeriods))
	for i, p := range sincePeriods {
		values[i] = p.value
	}
	return strings.Join(values, ", ")
}

// parseSince returns how far back a --since value reaches.
func parseSince(value string) (time.Duration, error) {
	for _, p := range sincePeriods {
		if p.value == value {
			return p.period, nil
		}
	}
	return 0, fmt.Errorf("want one of %s", sinceChoices())
}

// reportOutput is what `lucius report --format json` prints: the CLI's output
// contract, separate from the domain's types.
type reportOutput struct {
	Models            []modelOutput            `json:"models"`
	Period            periodOutput             `json:"period"`
	Context           contextOutput            `json:"context"`
	HarnessCalls      []harnessCallOutput      `json:"harness_calls"`
	Tools             []toolOutput             `json:"tools"`
	RequestEndReasons []requestEndReasonOutput `json:"request_end_reasons"`
	Reasoning         []reasoningOutput        `json:"reasoning"`
	SessionGroups     sessionGroupsOutput      `json:"session_groups"`
	Sessions          []sessionOutput          `json:"sessions"`
}

type toolOutput struct {
	Tool            string `json:"tool"`
	Calls           int    `json:"calls"`
	Results         int    `json:"results"`
	KnownOutcomes   int    `json:"known_outcomes"`
	Errors          int    `json:"errors"`
	ErrorRate       *int64 `json:"error_rate_bps"`
	MarkedUnhelpful int    `json:"marked_unhelpful"`
}

type requestEndReasonOutput struct {
	Model    string `json:"model"`
	Reason   string `json:"reason"`
	Requests int    `json:"requests"`
	Share    int64  `json:"share_bps"`
}

type reasoningOutput struct {
	Model            string      `json:"model"`
	Effort           *string     `json:"effort"`
	Requests         int         `json:"requests"`
	Cost             json.Number `json:"cost_usd"`
	CostPerRequest   json.Number `json:"cost_per_request_usd"`
	MeasuredRequests int         `json:"measured_requests"`
	ReasoningTokens  *int64      `json:"reasoning_tokens"`
	ReasoningShare   *int64      `json:"reasoning_share_bps"`
}

type sessionGroupsOutput struct {
	ByKind    []sessionGroupOutput `json:"by_kind"`
	ByAgent   []sessionGroupOutput `json:"by_agent"`
	ByProject []projectGroupOutput `json:"by_project"`
}

type sessionGroupOutput struct {
	Name                    string      `json:"name"`
	Sessions                int         `json:"sessions"`
	Requests                int         `json:"requests"`
	Cost                    json.Number `json:"cost_usd"`
	StartupSessions         int         `json:"startup_sessions"`
	StartupPromptTokens     int64       `json:"startup_prompt_tokens"`
	MeanStartupPromptTokens *float64    `json:"mean_startup_prompt_tokens"`
}

type projectGroupOutput struct {
	sessionGroupOutput
	InstructionSamples    int      `json:"instruction_samples"`
	MeanInstructionTokens *float64 `json:"mean_instruction_tokens"`
}

type sessionOutput struct {
	ID                       string      `json:"id"`
	ParentID                 *string     `json:"parent_id"`
	Project                  string      `json:"project"`
	Kind                     string      `json:"kind"`
	Agent                    string      `json:"agent"`
	StartedAt                time.Time   `json:"started_at"`
	Requests                 int         `json:"requests"`
	TotalTokens              int64       `json:"total_tokens"`
	Cost                     json.Number `json:"cost_usd"`
	CostIncludingSubagents   json.Number `json:"cost_including_subagents_usd"`
	StartupPromptTokens      *int64      `json:"startup_prompt_tokens"`
	PeakPromptTokens         *int64      `json:"peak_prompt_tokens"`
	MessagesGrowthPerRequest *float64    `json:"messages_growth_per_request"`
}

type harnessCallOutput struct {
	Category     string          `json:"category"`
	Requests     int             `json:"requests"`
	PromptTokens int64           `json:"prompt_tokens"`
	Cost         json.Number     `json:"cost_usd"`
	Purposes     []purposeOutput `json:"purposes"`
}

type purposeOutput struct {
	Purpose      string      `json:"purpose"`
	Requests     int         `json:"requests"`
	PromptTokens int64       `json:"prompt_tokens"`
	Cost         json.Number `json:"cost_usd"`
}

// contextOutput is the context section: five categories of prompt tokens that
// add up to prompt_tokens, the overestimated requests, the size bands and the
// compactions.
type contextOutput struct {
	ToolDefinitions       contextPartOutput `json:"tool_definitions"`
	Instructions          contextPartOutput `json:"instructions"`
	Messages              contextPartOutput `json:"messages"`
	HarnessCalls          contextPartOutput `json:"harness_calls"`
	Unknown               contextPartOutput `json:"unknown"`
	PromptTokens          int64             `json:"prompt_tokens"`
	RequestsOverestimated int               `json:"requests_overestimated"`
	Above100k             sizeBandOutput    `json:"above_100k"`
	Above200k             sizeBandOutput    `json:"above_200k"`
	Compactions           compactionsOutput `json:"compactions"`
}

type sizeBandOutput struct {
	Requests     int         `json:"requests"`
	PromptTokens int64       `json:"prompt_tokens"`
	Share        int64       `json:"share_bps"`
	Cost         json.Number `json:"cost_usd"`
}

type contextPartOutput struct {
	Tokens   int64 `json:"tokens"`
	Share    int64 `json:"share_bps"`
	Requests int   `json:"requests"`
}

type compactionsOutput struct {
	Count        int   `json:"count"`
	TokensBefore int64 `json:"tokens_before"`
	TokensAfter  int64 `json:"tokens_after"`
}

// periodOutput is the span of time the report covers, in RFC 3339; an open
// end is null.
type periodOutput struct {
	From *time.Time `json:"from"`
	To   *time.Time `json:"to"`
}

type modelOutput struct {
	Model        string      `json:"model"`
	Requests     int         `json:"requests"`
	Input        int64       `json:"input_tokens"`
	Output       int64       `json:"output_tokens"`
	CacheRead    int64       `json:"cache_read_tokens"`
	CacheWrite   int64       `json:"cache_write_tokens"`
	TotalTokens  int64       `json:"total_tokens"`
	Cost         json.Number `json:"cost_usd"`
	CacheHitRate int64       `json:"cache_hit_rate_bps"`
}

func newPeriodOutput(p usage.Period) periodOutput {
	return periodOutput{From: p.From, To: p.To}
}

func newReportOutput(r usage.Report) reportOutput {
	out := reportOutput{
		Models:            []modelOutput{}, // [] rather than null when empty
		Period:            newPeriodOutput(r.Period),
		Context:           newContextOutput(r.Context),
		HarnessCalls:      make([]harnessCallOutput, len(r.HarnessCalls)),
		Tools:             make([]toolOutput, len(r.Tools)),
		RequestEndReasons: make([]requestEndReasonOutput, len(r.RequestEndReasons)),
		Reasoning:         make([]reasoningOutput, len(r.Reasoning)),
		SessionGroups: sessionGroupsOutput{
			ByKind:    newSessionGroupOutputs(r.SessionGroups.ByKind),
			ByAgent:   newSessionGroupOutputs(r.SessionGroups.ByAgent),
			ByProject: newProjectGroupOutputs(r.SessionGroups.ByProject),
		},
		Sessions: make([]sessionOutput, len(r.Sessions)),
	}
	for _, m := range r.Models {
		out.Models = append(out.Models, modelOutput{
			Model:        m.Model,
			Requests:     m.Requests,
			Input:        m.Input,
			Output:       m.Output,
			CacheRead:    m.CacheRead,
			CacheWrite:   m.CacheWrite,
			TotalTokens:  m.TotalTokens,
			Cost:         json.Number(dollars(m.Cost)),
			CacheHitRate: int64(m.CacheHitRate),
		})
	}
	for i, c := range r.HarnessCalls {
		out.HarnessCalls[i] = newHarnessCallOutput(c)
	}
	for i, row := range r.Tools {
		out.Tools[i] = toolOutput{
			Tool:            row.Tool,
			Calls:           row.Calls,
			Results:         row.Results,
			KnownOutcomes:   row.KnownOutcomes,
			Errors:          row.Errors,
			ErrorRate:       (*int64)(row.ErrorRate),
			MarkedUnhelpful: row.MarkedUnhelpful,
		}
	}
	for i, row := range r.RequestEndReasons {
		out.RequestEndReasons[i] = requestEndReasonOutput{
			Model:    row.Model,
			Reason:   string(row.Reason),
			Requests: row.Requests,
			Share:    int64(row.Share),
		}
	}
	for i, row := range r.Reasoning {
		out.Reasoning[i] = reasoningOutput{
			Model: row.Model, Requests: row.Requests,
			Cost:             json.Number(dollars(row.Cost)),
			CostPerRequest:   json.Number(dollars(row.CostPerRequest)),
			MeasuredRequests: row.MeasuredRequests,
			ReasoningTokens:  row.ReasoningTokens,
			ReasoningShare:   (*int64)(row.ReasoningShare),
		}
		if row.Effort != "" {
			out.Reasoning[i].Effort = new(string(row.Effort))
		}
	}
	for i := range r.Sessions {
		out.Sessions[i] = newSessionOutput(&r.Sessions[i])
	}
	return out
}

func newSessionGroupOutputs(groups []usage.SessionGroupTotals) []sessionGroupOutput {
	out := make([]sessionGroupOutput, len(groups))
	for i := range groups {
		out[i] = newSessionGroupOutput(&groups[i])
	}
	return out
}

func newProjectGroupOutputs(groups []usage.SessionGroupTotals) []projectGroupOutput {
	out := make([]projectGroupOutput, len(groups))
	for i := range groups {
		group := &groups[i]
		out[i] = projectGroupOutput{
			sessionGroupOutput:    newSessionGroupOutput(group),
			InstructionSamples:    group.InstructionSamples,
			MeanInstructionTokens: group.MeanInstructionTokens,
		}
	}
	return out
}

func newSessionGroupOutput(group *usage.SessionGroupTotals) sessionGroupOutput {
	return sessionGroupOutput{
		Name:                    group.Name,
		Sessions:                group.Sessions,
		Requests:                group.Requests,
		Cost:                    json.Number(dollars(group.Cost)),
		StartupSessions:         group.StartupSessions,
		StartupPromptTokens:     group.StartupPromptTokens,
		MeanStartupPromptTokens: group.MeanStartupPromptTokens,
	}
}

func newSessionOutput(t *usage.SessionTotals) sessionOutput {
	out := sessionOutput{
		ID:                       t.Session.ID,
		Project:                  t.Session.Project,
		Kind:                     string(t.Session.Kind),
		Agent:                    t.Session.Agent,
		StartedAt:                t.Session.StartedAt.UTC(),
		Requests:                 t.Requests,
		TotalTokens:              t.TotalTokens,
		Cost:                     json.Number(dollars(t.Cost)),
		CostIncludingSubagents:   json.Number(dollars(t.CostIncludingSubagents)),
		StartupPromptTokens:      t.StartupPromptTokens,
		PeakPromptTokens:         t.PeakPromptTokens,
		MessagesGrowthPerRequest: t.MessagesGrowthPerRequest,
	}
	if t.Session.ParentID != "" {
		out.ParentID = &t.Session.ParentID
	}
	return out
}

func newHarnessCallOutput(c usage.HarnessCallTotals) harnessCallOutput {
	out := harnessCallOutput{
		Category:     string(c.Category),
		Requests:     c.Requests,
		PromptTokens: c.PromptTokens,
		Cost:         json.Number(dollars(c.Cost)),
		Purposes:     make([]purposeOutput, len(c.Purposes)),
	}
	for i, p := range c.Purposes {
		out.Purposes[i] = purposeOutput{
			Purpose:      p.Purpose,
			Requests:     p.Requests,
			PromptTokens: p.PromptTokens,
			Cost:         json.Number(dollars(p.Cost)),
		}
	}
	return out
}

func newContextOutput(c usage.ContextTotals) contextOutput {
	return contextOutput{
		ToolDefinitions:       newContextPartOutput(c.ToolDefinitions),
		Instructions:          newContextPartOutput(c.Instructions),
		Messages:              newContextPartOutput(c.Messages),
		HarnessCalls:          newContextPartOutput(c.HarnessCalls),
		Unknown:               newContextPartOutput(c.Unknown),
		PromptTokens:          c.PromptTokens,
		RequestsOverestimated: c.RequestsOverestimated,
		Above100k:             newSizeBandOutput(c.Above100k),
		Above200k:             newSizeBandOutput(c.Above200k),
		Compactions: compactionsOutput{
			Count:        c.Compactions.Count,
			TokensBefore: c.Compactions.TokensBefore,
			TokensAfter:  c.Compactions.TokensAfter,
		},
	}
}

func newContextPartOutput(p usage.ContextPart) contextPartOutput {
	return contextPartOutput{Tokens: p.Tokens, Share: int64(p.Share), Requests: p.Requests}
}

func newSizeBandOutput(b usage.SizeBand) sizeBandOutput {
	return sizeBandOutput{Requests: b.Requests, PromptTokens: b.PromptTokens, Share: int64(b.Share), Cost: json.Number(dollars(b.Cost))}
}

// reportWithFindingsOutput is what `lucius report --with-findings` prints: the
// report's own keys, then the findings.
type reportWithFindingsOutput struct {
	reportOutput
	findingsOutput
}

// findingsOutput is worded for a person or a model to read; the numbers
// behind it are in the report.
type findingsOutput struct {
	Findings          []findingOutput  `json:"findings"`
	NotEnoughEvidence []unjudgedOutput `json:"not_enough_evidence"`
}

type findingOutput struct {
	Kind     string   `json:"kind"`
	Claim    string   `json:"claim"`
	Evidence []string `json:"evidence"`
	Try      string   `json:"try"`
	Limits   string   `json:"limits"`
}

type unjudgedOutput struct {
	Kind   string `json:"kind"`
	Reason string `json:"reason"`
}

func newFindingsOutput(f usage.Findings) findingsOutput {
	out := findingsOutput{
		Findings:          make([]findingOutput, len(f.Found)),
		NotEnoughEvidence: make([]unjudgedOutput, len(f.Unjudged)),
	}
	for i, finding := range f.Found {
		text := describe(finding)
		out.Findings[i] = findingOutput{
			Kind: string(finding.Kind()), Claim: text.claim, Evidence: text.evidence, Try: text.try, Limits: text.limits,
		}
	}
	for i, u := range f.Unjudged {
		out.NotEnoughEvidence[i] = unjudgedOutput{Kind: string(u.Kind), Reason: gapText(u.Gap)}
	}
	return out
}

// dollars writes an amount exactly, without float64: 99650000 nano-dollars is
// "0.09965", and whole amounts have no decimal point.
func dollars(n usage.NanoUSD) string {
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	const nano = 1_000_000_000
	s := fmt.Sprintf("%s%d.%09d", sign, n/nano, n%nano)
	return strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
}

// HelpText is the top-level usage message, printed by `lucius help` and after
// a command-line error.
const HelpText = `Usage: lucius <command>

Commands:
  report    print the usage report (--local <sessions dir> [--format json|table] [--since <period>] [--with-findings])
  findings  print only what deserves attention (--local <sessions dir> [--format json|table] [--since <period>])
  version   print the version
  help      show this help
`

func (a *App) Run(args []string) error {
	if len(args) == 0 {
		_, err := io.WriteString(a.Out, HelpText)
		return err
	}

	switch args[0] {
	case "report", "findings":
		return a.handleReportCommand(args[0], args[1:])
	case "version":
		_, err := fmt.Fprintln(a.Out, a.Version)
		return err
	case "help", "-h", "--help":
		_, err := io.WriteString(a.Out, HelpText)
		return err
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

// handleReportCommand runs report and findings, which build the same report
// and differ only in what they print.
func (a *App) handleReportCommand(command string, args []string) error {
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)

	local := flags.String("local", "", "sessions directory to report on")
	format := flags.String("format", "json", "output format: json or table")
	var ago time.Duration
	flags.Func("since", "report only the last period: "+sinceChoices(), func(value string) (err error) {
		ago, err = parseSince(value)
		return err
	})

	withFindings := false
	if command == "report" {
		flags.BoolVar(&withFindings, "with-findings", false, "print the findings too")
	}

	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("%s: %w", command, err)
	}

	if *local == "" {
		return fmt.Errorf("%s: --local is required", command)
	}
	if *format != "json" && *format != "table" {
		return fmt.Errorf("%s: unsupported format %q", command, *format)
	}

	if flags.NArg() > 0 {
		return fmt.Errorf("%s: unexpected arguments %q", command, flags.Args())
	}

	var period usage.Period
	if ago > 0 {
		// Whole seconds, so the period the report applies is the one it
		// prints. Rounded up, not down: to is excluded, so rounding down would
		// drop requests that finished earlier in the current second.
		now := a.Now().UTC()
		to := now.Truncate(time.Second)
		if to.Before(now) {
			to = to.Add(time.Second)
		}
		from := to.Add(-ago)
		period = usage.Period{From: &from, To: &to}
	}

	sessions := os.DirFS(*local)
	report, err := a.BuildReport(sessions, period)
	if err != nil {
		return err
	}
	if *format == "table" {
		if command == "findings" {
			return writeFindings(a.Out, report)
		}
		return writeTable(a.Out, report, withFindings)
	}

	out := json.NewEncoder(a.Out)
	switch {
	case command == "findings":
		return out.Encode(struct {
			Period periodOutput `json:"period"`
			findingsOutput
		}{newPeriodOutput(report.Period), newFindingsOutput(report.Findings)})
	case withFindings:
		return out.Encode(reportWithFindingsOutput{newReportOutput(report), newFindingsOutput(report.Findings)})
	}
	return out.Encode(newReportOutput(report))
}
