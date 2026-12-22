package usage_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/usage"
)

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
