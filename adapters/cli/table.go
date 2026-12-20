package cli

import (
	"cmp"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nirjan-dev/lucius/domain/usage"
)

// writeTable prints r for a person to read. Times are in UTC, shares in
// percent to one decimal place, and costs exact.
func writeTable(w io.Writer, r usage.Report) error {
	c := r.Context
	sessions, sessionContext := sessionTables(r.Sessions)
	sections := []string{
		"Period: " + periodText(r.Period),
		"",
		"MODELS",
		modelsTable(r.Models),
		"",
		"CONTEXT: prompt tokens by category",
		alignedTable([][]string{
			{"Category", "Tokens", "Share", "Requests"},
			partRow("Tool definitions", c.ToolDefinitions),
			partRow("Instructions", c.Instructions),
			partRow("Messages", c.Messages),
			partRow("Harness calls", c.HarnessCalls),
			partRow("Unknown", c.Unknown),
			{"Prompt", groupDigits(c.PromptTokens)},
		}),
		"Tool definitions, instructions and messages are the harness's estimates; prompt is measured.",
		fmt.Sprintf("Overestimated requests: %d", c.RequestsOverestimated),
		"",
		alignedTable([][]string{
			{"Prompt size", "Requests", "Prompt tokens", "Share", "Cost"},
			bandRow("Above 100k", c.Above100k),
			bandRow("Above 200k", c.Above200k),
		}),
		"",
		compactionsText(c.Compactions),
		"",
		"HARNESS CALLS",
		harnessCallsTable(r.HarnessCalls),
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
	}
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

func modelsTable(models []usage.ModelTotals) string {
	if len(models) == 0 {
		return "No requests in this period."
	}
	rows := [][]string{{"Model", "Requests", "Input", "Output", "Cache read", "Cache write", "Total tokens", "Cost", "Cache hit"}}
	for _, m := range models {
		rows = append(rows, []string{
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
	return alignedTable(rows)
}

func partRow(name string, p usage.ContextPart) []string {
	return []string{name, groupDigits(p.Tokens), percent(p.Share), groupDigits(int64(p.Requests))}
}

func bandRow(name string, b usage.SizeBand) []string {
	return []string{name, groupDigits(int64(b.Requests)), groupDigits(b.PromptTokens), percent(b.Share), "$" + dollars(b.Cost)}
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
	rows := [][]string{{"Category", "Purpose", "Requests", "Prompt tokens", "Cost"}}
	for _, c := range calls {
		category := string(c.Category)
		for _, p := range c.Purposes {
			rows = append(rows, harnessCallRow(category, p.Purpose, p.Requests, p.PromptTokens, p.Cost))
			category = ""
		}
		rows = append(rows, harnessCallRow("", "Total", c.Requests, c.PromptTokens, c.Cost))
	}
	return alignedTable(rows)
}

func harnessCallRow(category, purpose string, requests int, promptTokens int64, cost usage.NanoUSD) []string {
	return []string{category, purpose, groupDigits(int64(requests)), groupDigits(promptTokens), "$" + dollars(cost)}
}

const noSessions = "No sessions in this period."

func sessionGroupsTable(column string, groups []usage.SessionGroupTotals, empty string) string {
	if len(groups) == 0 {
		return empty
	}
	rows := make([][]string, len(groups)+1)
	rows[0] = []string{column, "Sessions", "Requests", "Cost", "Starts", "Start-up tokens", "Mean per start"}
	byProject := column == "Project"
	if byProject {
		rows[0] = append(rows[0], "Prompts measured", "Mean instruction tokens")
	}
	for i := range groups {
		group := &groups[i]
		row := make([]string, 0, len(rows[0]))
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
		rows[i+1] = row
	}
	return alignedTable(rows)
}

// Both tables use the same ID labels and own-cost order.
func sessionTables(sessions []usage.SessionTotals) (summary, context string) {
	if len(sessions) == 0 {
		return noSessions, noSessions
	}
	ids := sessionIDSuffixes(sessions)
	rows := make([][]string, len(sessions)+1)
	rows[0] = []string{"ID", "Parent", "Project", "Kind", "Agent", "Started UTC", "Requests", "Total tokens", "Cost", "Including subagents"}
	prompts := make([][]string, len(sessions)+1)
	prompts[0] = []string{"ID", "Start-up prompt tokens", "Peak prompt tokens", "Messages growth/request"}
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
		rows[i+1] = []string{
			id, parent, cmp.Or(s.Project, "Unknown"), string(s.Kind), agent,
			s.StartedAt.UTC().Format(time.DateTime),
			groupDigits(int64(t.Requests)),
			groupDigits(t.TotalTokens),
			cost, including,
		}
		prompts[i+1] = []string{
			id, tokenCount(t.StartupPromptTokens), tokenCount(t.PeakPromptTokens),
			meanTokens(t.MessagesGrowthPerRequest),
		}
	}
	return alignedTable(rows), alignedTable(prompts)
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

// alignedTable lines up rows in columns two spaces apart: the first column
// to the left, the others to the right. A short row leaves its last columns
// empty, and no line ends in spaces.
func alignedTable(rows [][]string) string {
	var widths []int
	for _, row := range rows {
		for i, cell := range row {
			if i == len(widths) {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], utf8.RuneCountInString(cell))
		}
	}
	lines := make([]string, len(rows))
	for r, row := range rows {
		var line strings.Builder
		for i, width := range widths {
			cell := ""
			if i < len(row) {
				cell = row[i]
			}
			if i == 0 {
				fmt.Fprintf(&line, "%-*s", width, cell)
			} else {
				fmt.Fprintf(&line, "  %*s", width, cell)
			}
		}
		lines[r] = strings.TrimRight(line.String(), " ")
	}
	return strings.Join(lines, "\n")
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

// percent writes basis points as a percentage to one decimal place, rounded
// half up: 3137 is "31.4%". Shares are never negative.
func percent(bps usage.BasisPoints) string {
	tenths := (int64(bps) + 5) / 10
	return fmt.Sprintf("%d.%d%%", tenths/10, tenths%10)
}
