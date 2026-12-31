package omp_test

import (
	"testing"
	"testing/fstest"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/harness/omp"
	"github.com/nirjan-dev/lucius/domain/usage"
)

func TestReportTools(t *testing.T) {
	// The replayed subagent and the parent use the same call ID.
	scout := file(taskHeader, initScout, withEntryID(readReply, "t1"), readStart, resultAt)
	sessions := fstest.MapFS{
		mainSessionPath:              file(header1, readStart, readReply, resultAt),
		sessionDir + "Explore.jsonl": scout,
		"copy/Explore.jsonl":         scout,
	}
	cases := []struct {
		name   string
		period usage.Period
		want   []usage.ToolTotals
	}{
		{"one call per session, not per file", usage.Period{}, []usage.ToolTotals{{Tool: "read", Calls: 2, Results: 2, KnownOutcomes: 2, ErrorRate: new(usage.BasisPoints(0))}}},
		{"declarations at the start, executions and results later", usage.Period{From: nov2At("10:00:30.000"), To: nov2At("10:00:31.000")}, []usage.ToolTotals{{Tool: "read", Calls: 2, Results: 2, KnownOutcomes: 2, ErrorRate: new(usage.BasisPoints(0))}}},
		{"declarations at the end", usage.Period{To: nov2At("10:00:30.000")}, []usage.ToolTotals{}},
		{"only starts and results in the period", usage.Period{From: nov2At("10:00:30.001")}, []usage.ToolTotals{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := omp.Report(sessions, tc.period)
			assert.NoError(t, err)
			assert.Equal(t, tc.want, got.Tools)
		})
	}
}

func TestReportOrphanToolRecords(t *testing.T) {
	sessions := fstest.MapFS{mainSessionPath: file(header1, readStart, resultAt, assistantLarge1WithSnapshot)}
	got, err := omp.Report(sessions, usage.Period{})
	assert.NoError(t, err)
	assert.Equal(t, []usage.ToolTotals{}, got.Tools)
}

func TestReadSessionsToolCalls(t *testing.T) {
	// The same ID appears twice in one reply, on a retry and in a new
	// session. Neither a call ID nor an entry ID is required to count a call.
	const (
		aborted = `{"type":"message","id":"a1","timestamp":"2026-11-02T11:00:30.000+01:00","message":{"role":"assistant","stopReason":"aborted","content":[{"type":"thinking"},{"type":"toolCall","id":"c1","name":"read","arguments":{"path":"private.txt"}},{"type":"text","name":"decoy"},{"type":"toolCall","id":"c1","name":"grep"}]}}`
		retry   = `{"type":"message","id":"a2","timestamp":"2026-11-02T10:01:20.000Z","message":{"role":"assistant","stopReason":"error","content":[{"type":"toolCall","id":"c1","name":"read"}]}}`
		unnamed = `{"type":"message","timestamp":"2026-11-02T10:02:05.000Z","message":{"role":"assistant","content":[{"type":"toolCall","id":"c1"},{"type":"toolCall","name":"write"},{"type":"toolCall","name":"write"}]}}`
	)
	sessions := fstest.MapFS{mainSessionPath: file(aborted, header1, aborted, retry, taskHeader, unnamed)}
	got, err := omp.ReadSessions(sessions, usage.Period{})
	assert.NoError(t, err)
	assert.Equal(t, []usage.ToolCall{
		{SessionID: "s1", RequestEntryID: "a1", BlockIndex: 1, ID: "c1", Name: "read", CalledAt: *nov2At("10:00:30.000")},
		{SessionID: "s1", RequestEntryID: "a1", BlockIndex: 3, ID: "c1", Name: "grep", CalledAt: *nov2At("10:00:30.000")},
		{SessionID: "s1", RequestEntryID: "a2", ID: "c1", Name: "read", CalledAt: *nov2At("10:01:20.000")},
		{SessionID: "s3", ID: "c1", CalledAt: *nov2At("10:02:05.000")},
		{SessionID: "s3", BlockIndex: 1, Name: "write", CalledAt: *nov2At("10:02:05.000")},
		{SessionID: "s3", BlockIndex: 2, Name: "write", CalledAt: *nov2At("10:02:05.000")},
	}, got.ToolCalls)
}

func TestReadSessionsMalformedContentKeepsUsage(t *testing.T) {
	const (
		plain = `{"type":"message","id":"a1","timestamp":"2026-11-02T10:00:30Z","message":{"role":"assistant","content":"plain reply","usage":{"input":123}}}`
		mixed = `{"type":"message","id":"a2","timestamp":"2026-11-02T10:00:31Z","message":{"role":"assistant","content":[{"type":"text","id":42},{"type":"toolCall","id":"c1","name":"read","arguments":false}],"usage":{"input":456}}}`
	)
	got, err := omp.ReadSessions(fstest.MapFS{mainSessionPath: file(header1, plain, mixed)}, usage.Period{})
	assert.NoError(t, err)
	var inputs []int64
	for _, r := range got.Requests {
		inputs = append(inputs, r.Input)
	}
	assert.Equal(t, []int64{123, 456}, inputs)
	assert.Equal(t, []usage.ToolCall{
		{SessionID: "s1", RequestEntryID: "a2", BlockIndex: 1, ID: "c1", Name: "read", CalledAt: *nov2At("10:00:31.000")},
	}, got.ToolCalls)
}
