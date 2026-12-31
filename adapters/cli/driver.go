package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"math/big"
	"os"
	"os/exec"
	"time"

	"github.com/nirjan-dev/lucius/domain/usage"
)

// Driver runs the lucius binary at Binary. Ship copies sessions into Dir.
type Driver struct {
	Binary string
	Dir    string
}

func (d Driver) Ship(sessions fs.FS) error {
	return os.CopyFS(d.Dir, sessions)
}

// reportJSON is what `lucius report --format json` prints: the CLI's output
// contract, kept apart from the specification's types.
type reportJSON struct {
	Models []struct {
		Model        string      `json:"model"`
		Requests     int         `json:"requests"`
		Input        int64       `json:"input_tokens"`
		Output       int64       `json:"output_tokens"`
		CacheRead    int64       `json:"cache_read_tokens"`
		CacheWrite   int64       `json:"cache_write_tokens"`
		TotalTokens  int64       `json:"total_tokens"`
		Cost         json.Number `json:"cost_usd"`
		CacheHitRate int64       `json:"cache_hit_rate_bps"`
	} `json:"models"`
	Period struct {
		From *time.Time `json:"from"`
		To   *time.Time `json:"to"`
	} `json:"period"`
	Context struct {
		ToolDefinitions       contextPartJSON `json:"tool_definitions"`
		Instructions          contextPartJSON `json:"instructions"`
		Messages              contextPartJSON `json:"messages"`
		HarnessCalls          contextPartJSON `json:"harness_calls"`
		Unknown               contextPartJSON `json:"unknown"`
		PromptTokens          int64           `json:"prompt_tokens"`
		RequestsOverestimated int             `json:"requests_overestimated"`
		Above100k             sizeBandJSON    `json:"above_100k"`
		Above200k             sizeBandJSON    `json:"above_200k"`
		Compactions           struct {
			Count        int   `json:"count"`
			TokensBefore int64 `json:"tokens_before"`
			TokensAfter  int64 `json:"tokens_after"`
		} `json:"compactions"`
	} `json:"context"`
	HarnessCalls      []harnessCallJSON      `json:"harness_calls"`
	Tools             []toolJSON             `json:"tools"`
	RequestEndReasons []requestEndReasonJSON `json:"request_end_reasons"`
	Reasoning         []reasoningJSON        `json:"reasoning"`
	SessionGroups     struct {
		ByKind    []sessionGroupJSON `json:"by_kind"`
		ByAgent   []sessionGroupJSON `json:"by_agent"`
		ByProject []sessionGroupJSON `json:"by_project"`
	} `json:"session_groups"`
	Sessions []sessionJSON `json:"sessions"`
}

type reasoningJSON struct {
	Model            string      `json:"model"`
	Effort           string      `json:"effort"` // null for harness calls decodes as empty
	Requests         int         `json:"requests"`
	Cost             json.Number `json:"cost_usd"`
	CostPerRequest   json.Number `json:"cost_per_request_usd"`
	MeasuredRequests int         `json:"measured_requests"`
	ReasoningTokens  *int64      `json:"reasoning_tokens"`
	ReasoningShare   *int64      `json:"reasoning_share_bps"`
}

type toolJSON struct {
	Tool            string `json:"tool"`
	Calls           int    `json:"calls"`
	Results         int    `json:"results"`
	KnownOutcomes   int    `json:"known_outcomes"`
	Errors          int    `json:"errors"`
	ErrorRate       *int64 `json:"error_rate_bps"`
	MarkedUnhelpful int    `json:"marked_unhelpful"`
}

type requestEndReasonJSON struct {
	Model    string `json:"model"`
	Reason   string `json:"reason"`
	Requests int    `json:"requests"`
	Share    int64  `json:"share_bps"`
}

type sessionGroupJSON struct {
	Name                    string      `json:"name"`
	Sessions                int         `json:"sessions"`
	Requests                int         `json:"requests"`
	Cost                    json.Number `json:"cost_usd"`
	StartupSessions         int         `json:"startup_sessions"`
	StartupPromptTokens     int64       `json:"startup_prompt_tokens"`
	MeanStartupPromptTokens *float64    `json:"mean_startup_prompt_tokens"`
	InstructionSamples      int         `json:"instruction_samples"`
	MeanInstructionTokens   *float64    `json:"mean_instruction_tokens"`
}

func decodeSessionGroups(key string, groups []sessionGroupJSON) ([]usage.SessionGroupTotals, error) {
	totals := make([]usage.SessionGroupTotals, len(groups))
	for i, group := range groups {
		cost, err := nanoUSD(group.Cost)
		if err != nil {
			return nil, fmt.Errorf("decode lucius report: session_groups.%s[%d].cost_usd: %w", key, i, err)
		}
		totals[i] = usage.SessionGroupTotals{
			Name:                    group.Name,
			Sessions:                group.Sessions,
			Requests:                group.Requests,
			Cost:                    cost,
			StartupSessions:         group.StartupSessions,
			StartupPromptTokens:     group.StartupPromptTokens,
			MeanStartupPromptTokens: group.MeanStartupPromptTokens,
			InstructionSamples:      group.InstructionSamples,
			MeanInstructionTokens:   group.MeanInstructionTokens,
		}
	}
	return totals, nil
}

type sessionJSON struct {
	ID                       string      `json:"id"`
	ParentID                 string      `json:"parent_id"` // null leaves the ID empty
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

func (s sessionJSON) totals() (usage.SessionTotals, error) {
	cost, err := nanoUSD(s.Cost)
	if err != nil {
		return usage.SessionTotals{}, fmt.Errorf("cost_usd: %w", err)
	}
	costIncludingSubagents, err := nanoUSD(s.CostIncludingSubagents)
	if err != nil {
		return usage.SessionTotals{}, fmt.Errorf("cost_including_subagents_usd: %w", err)
	}
	return usage.SessionTotals{
		Session: usage.Session{
			ID:        s.ID,
			ParentID:  s.ParentID,
			Project:   s.Project,
			Kind:      usage.SessionKind(s.Kind),
			Agent:     s.Agent,
			StartedAt: s.StartedAt,
		},
		Requests:                 s.Requests,
		TotalTokens:              s.TotalTokens,
		Cost:                     cost,
		CostIncludingSubagents:   costIncludingSubagents,
		StartupPromptTokens:      s.StartupPromptTokens,
		PeakPromptTokens:         s.PeakPromptTokens,
		MessagesGrowthPerRequest: s.MessagesGrowthPerRequest,
	}, nil
}

type harnessCallJSON struct {
	Category     string      `json:"category"`
	Requests     int         `json:"requests"`
	PromptTokens int64       `json:"prompt_tokens"`
	Cost         json.Number `json:"cost_usd"`
	Purposes     []struct {
		Purpose      string      `json:"purpose"`
		Requests     int         `json:"requests"`
		PromptTokens int64       `json:"prompt_tokens"`
		Cost         json.Number `json:"cost_usd"`
	} `json:"purposes"`
}

func (c harnessCallJSON) totals() (usage.HarnessCallTotals, error) {
	cost, err := nanoUSD(c.Cost)
	if err != nil {
		return usage.HarnessCallTotals{}, fmt.Errorf("cost_usd: %w", err)
	}
	totals := usage.HarnessCallTotals{
		Category:     usage.HarnessCallCategory(c.Category),
		Requests:     c.Requests,
		PromptTokens: c.PromptTokens,
		Cost:         cost,
		Purposes:     make([]usage.PurposeTotals, len(c.Purposes)),
	}
	for i, p := range c.Purposes {
		cost, err := nanoUSD(p.Cost)
		if err != nil {
			return usage.HarnessCallTotals{}, fmt.Errorf("purposes[%d].cost_usd: %w", i, err)
		}
		totals.Purposes[i] = usage.PurposeTotals{
			Purpose:      p.Purpose,
			Requests:     p.Requests,
			PromptTokens: p.PromptTokens,
			Cost:         cost,
		}
	}
	return totals, nil
}

type contextPartJSON struct {
	Tokens   int64 `json:"tokens"`
	Share    int64 `json:"share_bps"`
	Requests int   `json:"requests"`
}

func (p contextPartJSON) part() usage.ContextPart {
	return usage.ContextPart{Tokens: p.Tokens, Share: usage.BasisPoints(p.Share), Requests: p.Requests}
}

type sizeBandJSON struct {
	Requests     int         `json:"requests"`
	PromptTokens int64       `json:"prompt_tokens"`
	Share        int64       `json:"share_bps"`
	Cost         json.Number `json:"cost_usd"`
}

func (b sizeBandJSON) band() (usage.SizeBand, error) {
	cost, err := nanoUSD(b.Cost)
	if err != nil {
		return usage.SizeBand{}, err
	}
	return usage.SizeBand{Requests: b.Requests, PromptTokens: b.PromptTokens, Share: usage.BasisPoints(b.Share), Cost: cost}, nil
}

func (d Driver) Report() (usage.Report, error) {
	return d.report()
}

func (d Driver) ReportForTheLast(period time.Duration) (usage.Report, error) {
	since, err := sinceFlag(period)
	if err != nil {
		return usage.Report{}, err
	}
	return d.report("--since", since)
}

// sinceFlag writes period the way --since spells it: hours below two days
// (1h, 24h), whole days from two days up (2d, 7d). The CLI decides which
// periods it accepts.
func sinceFlag(period time.Duration) (string, error) {
	const day = 24 * time.Hour
	switch {
	case period >= 2*day && period%day == 0:
		return fmt.Sprintf("%dd", period/day), nil
	case period > 0 && period%time.Hour == 0:
		return fmt.Sprintf("%dh", period/time.Hour), nil
	}
	return "", fmt.Errorf("--since takes whole hours or days, not %s", period)
}

// run decodes what a command prints as JSON into out.
func (d Driver) run(out any, command string, flags ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	args := append([]string{command, "--local", d.Dir, "--format", "json"}, flags...)
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, d.Binary, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("lucius %s: %w: %s", command, err, stderr.String())
	}
	if err := json.Unmarshal(stdout.Bytes(), out); err != nil {
		return fmt.Errorf("decode lucius %s: %w", command, err)
	}
	return nil
}

// Findings returns the kinds only: the wording is checked in the CLI's own
// tests.
func (d Driver) Findings() (found, unjudged []usage.FindingKind, err error) {
	type rule struct {
		Kind usage.FindingKind `json:"kind"`
	}
	var out struct {
		Findings          []rule `json:"findings"`
		NotEnoughEvidence []rule `json:"not_enough_evidence"`
	}
	if err := d.run(&out, "findings"); err != nil {
		return nil, nil, err
	}
	for _, r := range out.Findings {
		found = append(found, r.Kind)
	}
	for _, r := range out.NotEnoughEvidence {
		unjudged = append(unjudged, r.Kind)
	}
	return found, unjudged, nil
}

func (d Driver) report(flags ...string) (usage.Report, error) {
	var out reportJSON
	if err := d.run(&out, "report", flags...); err != nil {
		return usage.Report{}, err
	}
	report := usage.Report{Period: usage.Period{From: out.Period.From, To: out.Period.To}}
	for _, m := range out.Models {
		cost, err := nanoUSD(m.Cost)
		if err != nil {
			return usage.Report{}, fmt.Errorf("decode lucius report: %s cost_usd: %w", m.Model, err)
		}
		report.Models = append(report.Models, usage.ModelTotals{
			Model:        m.Model,
			Requests:     m.Requests,
			Input:        m.Input,
			Output:       m.Output,
			CacheRead:    m.CacheRead,
			CacheWrite:   m.CacheWrite,
			TotalTokens:  m.TotalTokens,
			Cost:         cost,
			CacheHitRate: usage.BasisPoints(m.CacheHitRate),
		})
	}
	above100k, err := out.Context.Above100k.band()
	if err != nil {
		return usage.Report{}, fmt.Errorf("decode lucius report: above_100k cost_usd: %w", err)
	}
	above200k, err := out.Context.Above200k.band()
	if err != nil {
		return usage.Report{}, fmt.Errorf("decode lucius report: above_200k cost_usd: %w", err)
	}
	report.Context = usage.ContextTotals{
		ToolDefinitions:       out.Context.ToolDefinitions.part(),
		Instructions:          out.Context.Instructions.part(),
		Messages:              out.Context.Messages.part(),
		HarnessCalls:          out.Context.HarnessCalls.part(),
		Unknown:               out.Context.Unknown.part(),
		PromptTokens:          out.Context.PromptTokens,
		RequestsOverestimated: out.Context.RequestsOverestimated,
		Above100k:             above100k,
		Above200k:             above200k,
		Compactions: usage.CompactionTotals{
			Count:        out.Context.Compactions.Count,
			TokensBefore: out.Context.Compactions.TokensBefore,
			TokensAfter:  out.Context.Compactions.TokensAfter,
		},
	}
	report.HarnessCalls = make([]usage.HarnessCallTotals, len(out.HarnessCalls))
	for i, c := range out.HarnessCalls {
		totals, err := c.totals()
		if err != nil {
			return usage.Report{}, fmt.Errorf("decode lucius report: harness_calls[%d]: %w", i, err)
		}
		report.HarnessCalls[i] = totals
	}
	report.Tools = make([]usage.ToolTotals, len(out.Tools))
	for i, row := range out.Tools {
		report.Tools[i] = usage.ToolTotals{
			Tool:            row.Tool,
			Calls:           row.Calls,
			Results:         row.Results,
			KnownOutcomes:   row.KnownOutcomes,
			Errors:          row.Errors,
			ErrorRate:       (*usage.BasisPoints)(row.ErrorRate),
			MarkedUnhelpful: row.MarkedUnhelpful,
		}
	}
	report.RequestEndReasons = make([]usage.RequestEndReasonTotals, len(out.RequestEndReasons))
	for i, row := range out.RequestEndReasons {
		report.RequestEndReasons[i] = usage.RequestEndReasonTotals{
			Model:    row.Model,
			Reason:   usage.RequestEndReason(row.Reason),
			Requests: row.Requests,
			Share:    usage.BasisPoints(row.Share),
		}
	}
	report.Reasoning = make([]usage.ReasoningTotals, len(out.Reasoning))
	for i, row := range out.Reasoning {
		cost, err := nanoUSD(row.Cost)
		if err != nil {
			return usage.Report{}, fmt.Errorf("decode lucius report: reasoning[%d] cost_usd: %w", i, err)
		}
		mean, err := nanoUSD(row.CostPerRequest)
		if err != nil {
			return usage.Report{}, fmt.Errorf("decode lucius report: reasoning[%d] cost_per_request_usd: %w", i, err)
		}
		report.Reasoning[i] = usage.ReasoningTotals{
			Model: row.Model, Effort: usage.Effort(row.Effort), Requests: row.Requests,
			Cost: cost, CostPerRequest: mean,
			MeasuredRequests: row.MeasuredRequests,
			ReasoningTokens:  row.ReasoningTokens,
			ReasoningShare:   (*usage.BasisPoints)(row.ReasoningShare),
		}
	}
	report.SessionGroups.ByKind, err = decodeSessionGroups("by_kind", out.SessionGroups.ByKind)
	if err != nil {
		return usage.Report{}, err
	}
	report.SessionGroups.ByAgent, err = decodeSessionGroups("by_agent", out.SessionGroups.ByAgent)
	if err != nil {
		return usage.Report{}, err
	}
	report.SessionGroups.ByProject, err = decodeSessionGroups("by_project", out.SessionGroups.ByProject)
	if err != nil {
		return usage.Report{}, err
	}
	report.Sessions = make([]usage.SessionTotals, len(out.Sessions))
	for i, s := range out.Sessions {
		totals, err := s.totals()
		if err != nil {
			return usage.Report{}, fmt.Errorf("decode lucius report: sessions[%d]: %w", i, err)
		}
		report.Sessions[i] = totals
	}
	return report, nil
}

// nanoUSD reads a dollar amount such as 0.09965 exactly, without going
// through float64. A missing amount reads as zero, so the spec's diff shows it.
func nanoUSD(n json.Number) (usage.NanoUSD, error) {
	if n == "" {
		return 0, nil
	}
	r, ok := new(big.Rat).SetString(string(n))
	if !ok {
		return 0, fmt.Errorf("not a number: %q", n)
	}
	r.Mul(r, big.NewRat(1_000_000_000, 1))
	if !r.IsInt() || !r.Num().IsInt64() {
		return 0, fmt.Errorf("%q is not a whole number of nano-dollars", n)
	}
	return usage.NanoUSD(r.Num().Int64()), nil
}
