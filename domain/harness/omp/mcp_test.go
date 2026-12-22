package omp_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/nirjan-dev/lucius/domain/harness/omp"
	"github.com/nirjan-dev/lucius/domain/usage"
)

func TestReadSessionsMCPServerFromMatchedResult(t *testing.T) {
	const lookup = "mcp__price_catalog_lookup"
	cases := []struct {
		name, tool, details, want string
	}{
		{"underscore in server", lookup, `{"serverName":"price_catalog","token":"synthetic-private"}`, "price_catalog"},
		{"underscore in tool", lookup, `{"serverName":"price"}`, "price"},
		{"underscores in both", "mcp__price_catalog_find_item", `{"serverName":"price_catalog"}`, "price_catalog"},
		{"original spelling", "mcp__my_price_catalog_find_item", `{"serverName":"My.Price-Catalog"}`, "My.Price-Catalog"},
		{"not a complete prefix", lookup, `{"serverName":"price_cat"}`, ""},
		{"no tool after server", lookup, `{"serverName":"price_catalog_lookup"}`, ""},
		{"unsafe spelling", lookup, `{"serverName":"price/catalog"}`, ""},
		{"ambiguous without server", lookup, `{"mcpToolName":"lookup"}`, ""},
		{"unambiguous without server", "mcp__n8n_run", `{}`, "n8n"},
		{"conflicting server", "mcp__n8n_run", `{"serverName":"synthetic-private"}`, ""},
		{"empty server", "mcp__n8n_run", `{"serverName":""}`, ""},
		{"wrong server type", "mcp__n8n_run", `{"serverName":42}`, ""},
		{"malformed details", lookup, `["price_catalog"]`, ""},
		{"malformed tool", "mcp__price__lookup", `{"serverName":"price"}`, ""},
		{"ordinary tool", "read", `{"serverName":"synthetic-private"}`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			call := fmt.Sprintf(`{"type":"message","timestamp":"2026-11-02T10:00:30Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"c","name":%q}]}}`, tc.tool)
			result := fmt.Sprintf(`{"type":"message","timestamp":"2026-11-02T10:00:40Z","message":{"role":"toolResult","toolCallId":"c","toolName":%q,"details":%s,"isError":true,"content":[{"type":"text","text":"synthetic-private"}]}}`, tc.tool, tc.details)
			// The failed result occurs after the period and precedes the call in file order.
			got, err := omp.ReadSessions(singleSession([]string{result, call}), usage.Period{To: nov2At("10:00:35.000")})
			assert.NoError(t, err)
			assert.Equal(t, []usage.ToolCall{{
				SessionID: "s1", ID: "c", Name: tc.tool, CalledAt: *nov2At("10:00:30.000"),
				Result: &usage.ToolResult{IsError: new(true)}, MCPServer: tc.want,
			}}, got.ToolCalls)
			assert.NotContains(t, fmt.Sprintf("%+v %+v", got, *got.ToolCalls[0].Result), "synthetic-private")
		})
	}
}

func TestReadSessionsMCPServerFollowsResultMatch(t *testing.T) {
	const (
		call   = `{"type":"message","timestamp":"2026-11-02T10:00:30Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"c","name":"mcp__price_catalog_lookup"}]}}`
		first  = `{"type":"message","timestamp":"2026-11-02T10:00:40Z","message":{"role":"toolResult","toolCallId":"c","details":{"serverName":"price_catalog"},"isError":false}}`
		second = `{"type":"message","timestamp":"2026-11-02T10:00:50Z","message":{"role":"toolResult","toolCallId":"c","details":{"serverName":"price"},"isError":true}}`
	)
	// Conflicting results in the parent must not pick a server. The
	// subagent reuses the ID for two distinct, unambiguous pairs.
	got, err := omp.ReadSessions(singleSession([]string{call, first, second, taskHeader, call, first, call, second}), usage.Period{})
	assert.NoError(t, err)
	var servers []string
	for _, c := range got.ToolCalls {
		servers = append(servers, c.MCPServer)
	}
	assert.Equal(t, []string{"", "price_catalog", "price"}, servers)
}

func TestReadSessionsMCPServerWithoutResult(t *testing.T) {
	// The tool identifier alone must establish where the server name ends.
	const prefix = "mcp__n8n_"
	longest := prefix + strings.Repeat("x", 64-len(prefix))
	cases := []struct{ tool, want string }{
		{"mcp__n8n_run", "n8n"},
		{longest, "n8n"},
		{longest + "x", ""},
		{"mcp__price_catalog_lookup", ""},
		{"mcp__", ""},
		{"mcp__n8n", ""},
		{"mcp__n8n_", ""},
		{"mcp___run", ""},
		{"mcp__n8n__run", ""},
		{"mcp__n8n_bad name", ""},
		{"other_mcp__n8n_run", ""},
		{"read", ""},
	}
	for _, tc := range cases {
		t.Run(tc.tool, func(t *testing.T) {
			line := fmt.Sprintf(`{"type":"message","timestamp":"2026-11-02T10:00:30Z","message":{"role":"assistant","content":[{"type":"toolCall","name":%q,"arguments":{"serverName":"price_catalog"}}]}}`, tc.tool)
			got, err := omp.ReadSessions(singleSession([]string{line}), usage.Period{})
			assert.NoError(t, err)
			assert.Equal(t, []usage.ToolCall{{SessionID: "s1", Name: tc.tool, CalledAt: *nov2At("10:00:30.000"), MCPServer: tc.want}}, got.ToolCalls)
		})
	}
}
