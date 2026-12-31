package omp_test

import (
	"fmt"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/nirjan-dev/lucius/domain/harness/omp"
	"github.com/nirjan-dev/lucius/domain/usage"
)

const retryRead = `{"type":"message","id":"r2","timestamp":"2026-11-02T10:01:00Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"call_01","name":"read"}]}}`

func TestReadSessionsMatchesToolResults(t *testing.T) {
	const (
		failure      = `{"type":"message","timestamp":"2026-11-02T10:01:10Z","message":{"role":"toolResult","toolCallId":"call_01","toolName":"read","isError":true}}`
		search       = `{"type":"message","timestamp":"2026-11-02T10:00:30Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"call_01","name":"grep"}]}}`
		searchResult = `{"type":"message","timestamp":"2026-11-02T10:00:40Z","message":{"role":"toolResult","toolCallId":"call_01","toolName":"grep","isError":true}}`
		noName       = `{"type":"message","timestamp":"2026-11-02T10:00:40Z","message":{"role":"toolResult","toolCallId":"call_01","isError":true}}`
		noID         = `{"type":"message","timestamp":"2026-11-02T10:00:30Z","message":{"role":"assistant","content":[{"type":"toolCall","name":"read"}]}}`
		noIDResult   = `{"type":"message","timestamp":"2026-11-02T10:00:40Z","message":{"role":"toolResult","toolName":"read","isError":true}}`
	)
	success := &usage.ToolResult{IsError: new(false)}
	failed := &usage.ToolResult{IsError: new(true)}
	cases := []struct {
		name  string
		lines []string
		want  []*usage.ToolResult
	}{
		{"result first, no tool name", []string{noName, readReply}, []*usage.ToolResult{failed}},
		{"missing IDs never join", []string{noID, noIDResult}, []*usage.ToolResult{nil}},
		{"incompatible names", []string{readReply, searchResult}, []*usage.ToolResult{nil}},
		{"separate sessions", []string{readReply, taskHeader, resultAt}, []*usage.ToolResult{nil}},
		{"first session has its own result", []string{readReply, failure, taskHeader, withEntryID(readReply, "t1"), resultAt}, []*usage.ToolResult{failed, success}},
		{"different names, mixed order", []string{searchResult, readReply, search, resultAt}, []*usage.ToolResult{success, failed}},
		{"same name, consecutive pairs", []string{readReply, failure, retryRead, resultAt}, []*usage.ToolResult{failed, success}},
		{"retry has no result", []string{readReply, failure, retryRead}, []*usage.ToolResult{failed, nil}},
		{"overlapping declarations", []string{readReply, retryRead, failure, resultAt}, []*usage.ToolResult{nil, nil}},
		{"unnamed result also conflicts", []string{readReply, resultAt, noName}, []*usage.ToolResult{nil}},
		{"conflicting results", []string{readReply, failure, resultAt}, []*usage.ToolResult{nil}},
		{"conflicting results surround call", []string{resultAt, readReply, failure}, []*usage.ToolResult{nil}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := omp.ReadSessions(singleSession(tc.lines), usage.Period{})
			assert.NoError(t, err)
			var results []*usage.ToolResult
			for _, call := range got.ToolCalls {
				results = append(results, call.Result)
			}
			assert.Equal(t, tc.want, results)
		})
	}
}

func TestReadSessionsResolvesReusedIDsBeforeFiltering(t *testing.T) {
	// Only the first request got a result. Its result is in the period,
	// but cannot be attributed to the retry.
	got, err := omp.ReadSessions(singleSession([]string{readReply, resultAt, retryRead}), usage.Period{From: nov2At("10:00:40.000")})
	assert.NoError(t, err)
	assert.Equal(t, []usage.ToolCall{
		{SessionID: "s1", RequestEntryID: "r2", ID: "call_01", Name: "read", CalledAt: *nov2At("10:01:00.000")},
	}, got.ToolCalls)
}

func TestReadSessionsToolResultFlags(t *testing.T) {
	cases := []struct {
		name  string
		flags string
		want  usage.ToolResult
	}{
		{"failed and marked unhelpful", `"isError":true,"useless":true`, usage.ToolResult{IsError: new(true), MarkedUnhelpful: true}},
		{"explicit success", `"isError":false`, usage.ToolResult{IsError: new(false)}},
		{"missing outcome", `"useless":true`, usage.ToolResult{MarkedUnhelpful: true}},
		{"invalid outcome", `"isError":"false","useless":true`, usage.ToolResult{MarkedUnhelpful: true}},
		{"invalid unhelpful flag", `"isError":true,"useless":"true"`, usage.ToolResult{IsError: new(true)}},
		{"null flags", `"isError":null,"useless":null`, usage.ToolResult{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			const secret = "synthetic-private-error"
			line := fmt.Sprintf(`{"type":"message","timestamp":"2026-11-02T10:00:40Z","message":{"role":"toolResult","toolCallId":"call_01","toolName":"read",%s,"content":[{"type":"text","text":%q}],"details":{"exitCode":1},"errorMessage":%q}}`, tc.flags, secret, secret)
			got, err := omp.ReadSessions(singleSession([]string{readReply, line}), usage.Period{})
			assert.NoError(t, err)
			assert.Equal(t, &tc.want, got.ToolCalls[0].Result)
			assert.NotContains(t, fmt.Sprintf("%+v %+v", got.ToolCalls, *got.ToolCalls[0].Result), secret)
		})
	}
}
