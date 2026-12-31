package cli

import (
	"cmp"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/jedib0t/go-pretty/v6/text"

	"github.com/nirjan-dev/lucius/domain/usage"
)

// writeTable prints r for a person to read, with the findings first if asked
// for. Times are in UTC, shares in percent to one decimal place, and costs
// exact.
func writeTable(w io.Writer, r usage.Report, withFindings bool) error {
	c := r.Context
	sessions, sessionContext := sessionTables(r.Sessions)
	sections := []string{"Period: " + periodText(r.Period), ""}
	if withFindings {
		sections = append(sections, findingsText(r.Findings), "")
	}
	sections = append(sections,
		"MODELS",
		modelsTable(r.Models),
		"",
		"CONTEXT: prompt tokens by category",
		contextTable(c),
		"Tool definitions, instructions and messages are the harness's estimates; prompt is measured.",
		fmt.Sprintf("Overestimated requests: %d", c.RequestsOverestimated),
		"",
		promptSizesTable(c),
		"",
		compactionsText(c.Compactions),
		"",
		"HARNESS CALLS",
		harnessCallsTable(r.HarnessCalls),
		"",
		"TOOLS",
		toolsTable(r.Tools),
		"",
		"HOW ASSISTANT REQUESTS ENDED",
		requestEndReasonsTable(r.RequestEndReasons),
		"",
		"REASONING BY MODEL AND EFFORT",
		reasoningTable(r.Reasoning),
		"",
		"SESSIONS BY KIND",
		sessionGroupsTable("Kind", r.SessionGroups.ByKind, noSessions),
		"",
		"SUBAGENTS BY AGENT",
		sessionGroupsTable("Agent", r.SessionGroups.ByAgent, "No subagents in this period."),
		"",
		"SESSIONS BY PROJECT",
		sessionGroupsTable("Project", r.SessionGroups.ByProject, noSessions),
		"",
		"SESSIONS",
		sessions,
		"",
		"SESSION CONTEXT",
		sessionContext,
	)
	_, err := io.WriteString(w, strings.Join(sections, "\n")+"\n")
	return err
}

// periodText is "all time" for a report with no period, otherwise its two
// ends in UTC to the second. An open end reads as the start of the sessions
// or as now.
func periodText(p usage.Period) string {
	if p.From == nil && p.To == nil {
		return "all time"
	}
	from, to := "the first session", "now"
	if p.From != nil {
		from = p.From.UTC().Format(time.DateTime) + " UTC"
	}
	if p.To != nil {
		to = p.To.UTC().Format(time.DateTime) + " UTC"
	}
	return from + " to " + to
}

// Each table starts with labels, followed by numbers. Costs, percentages
// and grouped counts are already strings, so align them explicitly.
func newReportTable(textColumns int, header table.Row) table.Writer {
	t := table.NewWriter()
	t.SetStyle(table.StyleLight)
	style := t.Style()
	style.Options = table.OptionsNoBorders
	style.Format.Header = text.FormatDefault
	style.Format.HeaderVAlign = text.VAlignBottom
	style.Format.HeaderAlign = text.AlignRight
	style.Format.RowAlign = text.AlignRight
	t.SuppressTrailingSpaces()

	labels := make([]table.ColumnConfig, textColumns)
	for i := range labels {
		labels[i] = table.ColumnConfig{Number: i + 1, Align: text.AlignLeft, AlignHeader: text.AlignLeft}
	}
	t.SetColumnConfigs(labels)
	t.AppendHeader(header)
	return t
}

func modelsTable(models []usage.ModelTotals) string {
	if len(models) == 0 {
		return "No requests in this period."
	}
	t := newReportTable(1, table.Row{"Model", "Requests", "Input", "Output", "Cache\nread", "Cache\nwrite", "Total\ntokens", "Cost", "Cache\nhit"})
	for _, m := range models {
		t.AppendRow(table.Row{
			m.Model,
			groupDigits(int64(m.Requests)),
			groupDigits(m.Input),
			groupDigits(m.Output),
			groupDigits(m.CacheRead),
			groupDigits(m.CacheWrite),
			groupDigits(m.TotalTokens),
			"$" + dollars(m.Cost),
			percent(m.CacheHitRate),
		})
	}
	return t.Render()
}

func contextTable(c usage.ContextTotals) string {
	t := newReportTable(1, table.Row{"Category", "Tokens", "Share", "Requests"})
	add := func(name string, p usage.ContextPart) {
		t.AppendRow(table.Row{name, groupDigits(p.Tokens), percent(p.Share), groupDigits(int64(p.Requests))})
	}
	add("Tool definitions", c.ToolDefinitions)
	add("Instructions", c.Instructions)
	add("Messages", c.Messages)
	add("Harness calls", c.HarnessCalls)
	add("Unknown", c.Unknown)
	t.AppendRow(table.Row{"Prompt", groupDigits(c.PromptTokens)})
	return t.Render()
}

func promptSizesTable(c usage.ContextTotals) string {
	t := newReportTable(1, table.Row{"Prompt size", "Requests", "Prompt tokens", "Share", "Cost"})
	add := func(name string, b usage.SizeBand) {
		t.AppendRow(table.Row{name, groupDigits(int64(b.Requests)), groupDigits(b.PromptTokens), percent(b.Share), "$" + dollars(b.Cost)})
	}
	add("Above 100k", c.Above100k)
	add("Above 200k", c.Above200k)
	return t.Render()
}

func compactionsText(c usage.CompactionTotals) string {
	if c.Count == 0 {
		return "Compactions: 0"
	}
	return fmt.Sprintf("Compactions: %d (%s tokens before, %s after, as the harness recorded them)",
		c.Count, groupDigits(c.TokensBefore), groupDigits(c.TokensAfter))
}

func harnessCallsTable(calls []usage.HarnessCallTotals) string {
	if len(calls) == 0 {
		return "No harness calls in this period."
	}
	t := newReportTable(2, table.Row{"Category", "Purpose", "Requests", "Prompt tokens", "Cost"})
	for _, c := range calls {
		category := string(c.Category)
		for _, p := range c.Purposes {
			t.AppendRow(harnessCallRow(category, p.Purpose, p.Requests, p.PromptTokens, p.Cost))
			category = ""
		}
		t.AppendRow(harnessCallRow("", "Total", c.Requests, c.PromptTokens, c.Cost))
	}
	return t.Render()
}

func harnessCallRow(category, purpose string, requests int, promptTokens int64, cost usage.NanoUSD) table.Row {
	return table.Row{category, purpose, groupDigits(int64(requests)), groupDigits(promptTokens), "$" + dollars(cost)}
}

func toolsTable(rows []usage.ToolTotals) string {
	if len(rows) == 0 {
		return "No tool calls in this period."
	}
	t := newReportTable(1, table.Row{"Tool", "Calls", "Results", "Known outcomes", "Errors", "Error rate", "Marked unhelpful"})
	for _, row := range rows {
		t.AppendRow(table.Row{
			cmp.Or(row.Tool, "Unknown"), groupDigits(int64(row.Calls)), groupDigits(int64(row.Results)),
			groupDigits(int64(row.KnownOutcomes)), groupDigits(int64(row.Errors)), optionalPercent(row.ErrorRate), groupDigits(int64(row.MarkedUnhelpful)),
		})
	}
	return t.Render()
}

func requestEndReasonsTable(rows []usage.RequestEndReasonTotals) string {
	if len(rows) == 0 {
		return "No assistant requests in this period."
	}
	t := newReportTable(2, table.Row{"Model", "How it ended", "Requests", "Share"})
	for _, row := range rows {
		t.AppendRow(table.Row{row.Model, endReasonLabel(row.Reason), groupDigits(int64(row.Requests)), percent(row.Share)})
	}
	return t.Render()
}

func endReasonLabel(reason usage.RequestEndReason) string {
	switch reason {
	case usage.FinishedReason:
		return "Finished normally"
	case usage.RequestedToolsReason:
		return "Requested tools"
	case usage.TokenLimitReason:
		return "Reached token limit"
	case usage.FailedReason:
		return "Request failed"
	case usage.InterruptedReason:
		return "Request interrupted"
	default:
		return "Reason unavailable"
	}
}

func reasoningTable(rows []usage.ReasoningTotals) string {
	if len(rows) == 0 {
		return "No requests in this period."
	}
	t := newReportTable(2, table.Row{
		"Model", "Effort", "Requests", "Cost", "Cost/request",
		"Measured\nrequests", "Reasoning\ntokens", "Share of\nmeasured output",
	})
	for _, row := range rows {
		effort := string(row.Effort)
		switch effort {
		case "":
			effort = "Harness calls"
		case "unknown":
			effort = "Unknown"
		}
		t.AppendRow(table.Row{
			row.Model, effort, groupDigits(int64(row.Requests)), "$" + dollars(row.Cost), "$" + dollars(row.CostPerRequest),
			groupDigits(int64(row.MeasuredRequests)), tokenCount(row.ReasoningTokens), optionalPercent(row.ReasoningShare),
		})
	}
	return t.Render()
}

const noSessions = "No sessions in this period."

func sessionGroupsTable(column string, groups []usage.SessionGroupTotals, empty string) string {
	if len(groups) == 0 {
		return empty
	}
	header := table.Row{column, "Sessions", "Requests", "Cost", "Starts", "Start-up\ntokens", "Mean tokens\nper start"}
	byProject := column == "Project"
	if byProject {
		header = append(header, "Prompts\nmeasured", "Mean instruction\ntokens")
	}
	t := newReportTable(1, header)
	for i := range groups {
		group := &groups[i]
		row := make(table.Row, 0, len(header))
		row = append(row,
			cmp.Or(group.Name, "Unknown"),
			groupDigits(int64(group.Sessions)),
			groupDigits(int64(group.Requests)),
			"$"+dollars(group.Cost),
			groupDigits(int64(group.StartupSessions)),
			groupDigits(group.StartupPromptTokens),
			meanTokens(group.MeanStartupPromptTokens),
		)
		if byProject {
			row = append(row, groupDigits(int64(group.InstructionSamples)), meanTokens(group.MeanInstructionTokens))
		}
		t.AppendRow(row)
	}
	return t.Render()
}

// Both tables use the same ID labels and own-cost order.
func sessionTables(sessions []usage.SessionTotals) (summary, context string) {
	if len(sessions) == 0 {
		return noSessions, noSessions
	}
	ids := sessionIDSuffixes(sessions)
	details := newReportTable(6, table.Row{
		"ID", "Parent", "Project", "Kind", "Agent", "Started UTC", "Requests", "Total\ntokens", "Cost", "Including\nsubagents",
	})
	prompts := newReportTable(1, table.Row{"ID", "Start-up prompt tokens", "Peak prompt tokens", "Messages growth/request"})
	for i := range sessions {
		t := &sessions[i]
		s := &t.Session
		parent, agent := "-", "-"
		if s.Kind == usage.SubagentSessionKind {
			parent = cmp.Or(ids[s.ParentID], "Unknown")
			agent = cmp.Or(s.Agent, "Unknown")
		}
		cost := "$" + dollars(t.Cost)
		including := cost
		if t.CostIncludingSubagents != t.Cost {
			including = "$" + dollars(t.CostIncludingSubagents)
		}
		id := ids[s.ID]
		details.AppendRow(table.Row{
			id, parent, cmp.Or(s.Project, "Unknown"), string(s.Kind), agent,
			s.StartedAt.UTC().Format(time.DateTime),
			groupDigits(int64(t.Requests)),
			groupDigits(t.TotalTokens),
			cost, including,
		})
		prompts.AppendRow(table.Row{
			id, tokenCount(t.StartupPromptTokens), tokenCount(t.PeakPromptTokens),
			meanTokens(t.MessagesGrowthPerRequest),
		})
	}
	return details.Render(), prompts.Render()
}

func tokenCount(tokens *int64) string {
	if tokens == nil {
		return "-"
	}
	return groupDigits(*tokens)
}

// sessionIDSuffixes gives each distinct ID one label across both columns,
// even when the parent has no row of its own.
func sessionIDSuffixes(sessions []usage.SessionTotals) map[string]string {
	labels := make(map[string]string, len(sessions))
	for i := range sessions {
		s := &sessions[i].Session
		labels[s.ID] = ""
		if s.ParentID != "" {
			labels[s.ParentID] = ""
		}
	}
	for id := range labels {
		labels[id] = extendSuffix(id, "", 8)
	}

	// Extend only colliding labels. A full ID stays put while longer IDs
	// sharing its suffix grow past it.
	counts := make(map[string]int, len(labels))
	for {
		clear(counts)
		for _, label := range labels {
			counts[label]++
		}
		extended := false
		for id, label := range labels {
			if counts[label] > 1 && len(label) < len(id) {
				labels[id] = extendSuffix(id, label, 1)
				extended = true
			}
		}
		if !extended {
			return labels
		}
	}
}

// extendSuffix takes up to n more characters from the end of the remaining ID.
func extendSuffix(id, suffix string, n int) string {
	start := len(id) - len(suffix)
	for ; start > 0 && n > 0; n-- {
		_, size := utf8.DecodeLastRuneInString(id[:start])
		start -= size
	}
	return id[start:]
}

// groupDigits writes n with a comma between each group of three digits:
// 1234567 is "1,234,567".
func groupDigits(n int64) string {
	return groupInteger(strconv.FormatInt(n, 10))
}

func meanTokens(mean *float64) string {
	if mean == nil {
		return "-"
	}
	whole, fraction, _ := strings.Cut(strconv.FormatFloat(*mean, 'f', 1, 64), ".")
	return groupInteger(whole) + "." + fraction
}

func groupInteger(digits string) string {
	if len(digits) <= 3 {
		return digits
	}
	sign := ""
	if digits[0] == '-' {
		sign, digits = "-", digits[1:]
	}
	var b strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	return sign + b.String()
}

func optionalPercent(bps *usage.BasisPoints) string {
	if bps == nil {
		return "-"
	}
	return percent(*bps)
}

// percent writes basis points as a percentage to one decimal place, rounded
// half up: 3137 is "31.4%". Shares are never negative.
func percent(bps usage.BasisPoints) string {
	tenths := (int64(bps) + 5) / 10
	return fmt.Sprintf("%d.%d%%", tenths/10, tenths%10)
}
