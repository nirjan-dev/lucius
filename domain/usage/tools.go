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
	CalledAt       time.Time   // when the declaring request finished
	Result         *ToolResult // nil when no result can be matched
	Skill          string      // skill requested, even if the call failed
	MCPServer      string      // empty for non-MCP tools or an unknown server
}

// ToolResult records what the harness reported, not what the output suggests.
type ToolResult struct {
	IsError         *bool // nil if the harness did not say
	MarkedUnhelpful bool
}

// ToolsOf groups declarations by exact tool name, most calls first.
// Ties sort by name, including the empty name for an unknown tool.
func ToolsOf(calls []ToolCall) []ToolTotals {
	byName := make(map[string]int)
	rows := []ToolTotals{}
	for i := range calls {
		call := &calls[i]
		index, found := byName[call.Name]
		if !found {
			index = len(rows)
			byName[call.Name] = index
			rows = append(rows, ToolTotals{Tool: call.Name})
		}
		row := &rows[index]
		row.Calls++
		if result := call.Result; result != nil {
			row.Results++
			if result.MarkedUnhelpful {
				row.MarkedUnhelpful++
			}
			if result.IsError != nil {
				row.KnownOutcomes++
				if *result.IsError {
					row.Errors++
				}
			}
		}
	}

	for i := range rows {
		row := &rows[i]
		if row.KnownOutcomes > 0 {
			row.ErrorRate = new(basisPoints(int64(row.Errors), int64(row.KnownOutcomes)))
		}
	}
	slices.SortFunc(rows, func(a, b ToolTotals) int {
		return cmp.Or(cmp.Compare(b.Calls, a.Calls), cmp.Compare(a.Tool, b.Tool))
	})
	return rows
}
