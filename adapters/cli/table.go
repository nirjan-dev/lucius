package cli

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/nirjan-dev/lucius/domain/usage"
)

// writeTable prints r for a person to read. Times are in UTC, shares in
// percent to one decimal place, and costs exact.
func writeTable(w io.Writer, r usage.Report) error {
	c := r.Context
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
			widths[i] = max(widths[i], len(cell))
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
	digits := strconv.FormatInt(n, 10)
	sign := ""
	if n < 0 {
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
