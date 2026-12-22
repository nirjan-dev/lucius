package usage

import (
	"cmp"
	"slices"
	"time"
)

// ToolCall is one tool invocation requested by the model, whether or not
// the harness ran it. The harness may reuse or omit the call ID.
type ToolCall struct {
	SessionID      string
	RequestEntryID string
	BlockIndex     int // zero-based position in the reply, including non-tool blocks
	ID             string
	Name           string
	CalledAt       time.Time // when the declaring request finished
}

// ToolsOf groups declarations by exact tool name, most calls first.
// Ties sort by name, including the empty name for an unknown tool.
func ToolsOf(calls []ToolCall) []ToolTotals {
	counts := make(map[string]int)
	for i := range calls {
		counts[calls[i].Name]++
	}

	rows := make([]ToolTotals, 0, len(counts))
	for name, count := range counts {
		rows = append(rows, ToolTotals{Tool: name, Calls: count})
	}
	slices.SortFunc(rows, func(a, b ToolTotals) int {
		return cmp.Or(cmp.Compare(b.Calls, a.Calls), cmp.Compare(a.Tool, b.Tool))
	})
	return rows
}
