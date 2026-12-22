package usage_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/usage"
)

func TestToolsOfResultRates(t *testing.T) {
	// Two of three known outcomes failed. Neither the missing result nor
	// the result without an outcome belongs in the denominator.
	calls := []usage.ToolCall{
		{Name: "read", Result: &usage.ToolResult{IsError: new(true), MarkedUnhelpful: true}},
		{Name: "read", Result: &usage.ToolResult{IsError: new(false)}},
		{Name: "read", Result: &usage.ToolResult{MarkedUnhelpful: true}},
		{Name: "read"},
		{Name: "read", Result: &usage.ToolResult{IsError: new(true)}},
		{Name: "grep", Result: &usage.ToolResult{IsError: new(false), MarkedUnhelpful: true}},
		{Name: "wait", Result: &usage.ToolResult{}},
	}
	assert.Equal(t, []usage.ToolTotals{
		{Tool: "read", Calls: 5, Results: 4, KnownOutcomes: 3, Errors: 2, ErrorRate: new(usage.BasisPoints(6667)), MarkedUnhelpful: 2},
		{Tool: "grep", Calls: 1, Results: 1, KnownOutcomes: 1, ErrorRate: new(usage.BasisPoints(0)), MarkedUnhelpful: 1},
		{Tool: "wait", Calls: 1, Results: 1},
	}, usage.ToolsOf(calls))
}

func TestToolsOf(t *testing.T) {
	calls := []usage.ToolCall{
		{SessionID: "main", Name: "read"},
		{SessionID: "main", Name: "grep"},
		{SessionID: "main", Name: "Read"},
		{SessionID: "scout", Name: "read"},
		{SessionID: "scout"},
	}
	assert.Equal(t, []usage.ToolTotals{
		{Tool: "read", Calls: 2},
		{Tool: "", Calls: 1},
		{Tool: "Read", Calls: 1},
		{Tool: "grep", Calls: 1},
	}, usage.ToolsOf(calls))
}
