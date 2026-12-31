package omp_test

import (
	"bufio"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/harness/omp"
	"github.com/nirjan-dev/lucius/domain/usage"
)

func TestReadSessions(t *testing.T) {
	cases := []struct {
		name            string
		reply, call     string
		replyID, callID string
	}{
		{"each request has its own entry ID", assistantLarge1, harnessCallSmall1, "e4", "e9"},
		{"missing entry IDs do not lose spend", assistantWithoutID, harnessCallWithoutID, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// The file was moved. Its name and directory describe s2 in blog,
			// but the header, written before the period, identifies s1 in shop.
			sessions := fstest.MapFS{secondSessionPath: file(header1, tc.reply, tc.call)}
			got, err := omp.ReadSessions(sessions, usage.Period{From: nov2At("10:00:15.000")})
			assert.NoError(t, err)

			assert.Equal(t, []usage.Session{
				{
					ID: "s1", Project: "shop", Kind: usage.MainSessionKind,
					StartedAt: time.Date(2026, time.November, 2, 10, 0, 0, 0, time.UTC),
				},
			}, got.Sessions)
			assert.Equal(t, []usage.Request{
				{
					SessionID: "s1", EntryID: tc.replyID, Model: "acme/large-1", EndReason: usage.UnknownReason, FirstAssistant: true,
					Input: 1000, Output: 200, CacheRead: 3000, CacheWrite: 400, Cost: 14_000_000,
				},
				{
					SessionID: "s1", EntryID: tc.callID, Model: "acme/small-1", Purpose: "title",
					Input: 600, Output: 20, Cost: 700_000,
				},
			}, got.Requests)
		})
	}
}

func TestReadSessionsMarksTheFirstAssistantBeforeFiltering(t *testing.T) {
	// Shop's first reply is too early. The scout starts a new session in
	// the same file. Its title comes first and its replies are out of clock order.
	sessions := fstest.MapFS{mainSessionPath: file(
		header1, assistantLarge1, assistantLarge2,
		taskHeader, harnessCallSmall1, assistantMedium1, withEntryID(assistantLarge2, "t1"),
	)}
	got, err := omp.ReadSessions(sessions, usage.Period{From: nov2At("10:01:20.000")})
	assert.NoError(t, err)

	var first []string
	for _, r := range got.Requests {
		if r.FirstAssistant {
			first = append(first, r.SessionID+"/"+r.EntryID)
		}
	}
	assert.Equal(t, []string{"s3/e8"}, first)
}

func TestReadSessionsKeepsContextBreaksInFileOrder(t *testing.T) {
	// The compaction and the late title are outside the window. Only the
	// compaction breaks the sequence. The middle reply is too early.
	sessions := fstest.MapFS{mainSessionPath: file(
		header1, assistantLarge2, compaction1, harnessCallSmall1, assistantMedium1NoToolSchemas,
		assistantLarge1WithSnapshot, assistantLarge1Aborted, harnessCallSmall1, assistantMedium1,
		compaction1, taskHeader, withEntryID(assistantLarge2, "t1"),
	)}
	period := usage.Period{From: nov2At("10:01:20.000"), To: nov2At("10:02:10.000")}
	got, err := omp.ReadSessions(sessions, period)
	assert.NoError(t, err)

	var afterBreak []string
	for _, r := range got.Requests {
		if r.AfterContextBreak {
			afterBreak = append(afterBreak, r.SessionID+"/"+r.EntryID)
		}
	}
	assert.Equal(t, []string{"s1/c8", "s1/c6"}, afterBreak)
	assert.Zero(t, got.Compactions)
}

func TestReadSessionsFirstAfterUserPrompt(t *testing.T) {
	cases := []struct {
		name    string
		session *fstest.MapFile
		period  usage.Period
		want    []string
	}{
		{
			name:    "a prompt before the period still introduces its first reply",
			session: file(header1, userAt, harnessCallSmall1, compaction1, assistantLarge1WithSnapshot, resultAt, assistantMedium1NoToolSchemas),
			period:  usage.Period{From: nov2At("10:00:30.000")},
			want:    []string{"c4"},
		},
		{
			name:    "an excluded first reply still consumes the prompt",
			session: file(header1, userAt, assistantLarge1WithSnapshot, assistantLarge2WithSnapshot, userAt, assistantMedium1NoToolSchemas),
			period:  usage.Period{From: nov2At("10:01:20.000")},
			want:    []string{"c8"},
		},
		{
			name:    "an aborted reply consumes the prompt even without a snapshot",
			session: file(header1, userAt, assistantLarge1Aborted, assistantMedium1NoToolSchemas),
			want:    []string{"c6"},
		},
		{
			name:    "no inherited prompt, then two user entries leading to one delegated reply",
			session: file(header1, userAt, taskHeader, initScout, assistantLarge1, userAt, userAt, assistantLarge2, assistantMedium1),
			want:    []string{"e6"},
		},
		{
			name:    "a tool result, compaction or untimed user line does not start a new prompt",
			session: file(header1, assistantLarge1, resultAt, assistantLarge2, compaction1, user, assistantMedium1),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := omp.ReadSessions(fstest.MapFS{mainSessionPath: tc.session}, tc.period)
			assert.NoError(t, err)
			var first []string
			for _, r := range got.Requests {
				if r.FirstAfterUserPrompt {
					first = append(first, r.EntryID)
				}
			}
			assert.Equal(t, tc.want, first)
		})
	}
}

func TestReadSessionsKindAndAgent(t *testing.T) {
	cases := []struct {
		name    string
		session *fstest.MapFile
		kind    usage.SessionKind
		agent   string
	}{
		{"task without an init is still a subagent", file(taskHeader), usage.SubagentSessionKind, ""},
		{"task keeps the agent definition's spelling", file(taskHeader, initScout), usage.SubagentSessionKind, "CodeScout"},
		{"legacy link and unnamed init establish delegation", file(legacyHeader, initUnnamed), usage.SubagentSessionKind, ""},
		{"first nonempty agent wins", file(legacyHeader, initUnnamed, initScout, initReviewer), usage.SubagentSessionKind, "CodeScout"},
		{"legacy link alone is not delegation", file(legacyHeader), usage.MainSessionKind, ""},
		{"init alone is not delegation", file(header1, initScout), usage.MainSessionKind, ""},
		{"init before the header is ignored", file(initScout, legacyHeader), usage.MainSessionKind, ""},
		{"fork with inherited init is independent", file(forkHeader, initScout), usage.MainSessionKind, ""},
		{"retry with inherited init is independent", file(retryHeader, initScout), usage.MainSessionKind, ""},
		{"continuation with inherited init is independent", file(continuationHeader, initScout), usage.MainSessionKind, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Session metadata is needed even when it all predates the period.
			sessions := fstest.MapFS{sessionDir + "Explore.jsonl": tc.session}
			got, err := omp.ReadSessions(sessions, usage.Period{From: nov2At("10:00:15.000")})
			assert.NoError(t, err)
			assert.Equal(t, 1, len(got.Sessions))
			assert.Equal(t, tc.kind, got.Sessions[0].Kind)
			assert.Equal(t, tc.agent, got.Sessions[0].Agent)
		})
	}
}

func TestReadSessionsCountsForkedHistoryOnce(t *testing.T) {
	type counted struct {
		requests, toolCalls []string
		compactions         int
	}
	const forkPath = "--srv-dev-blog--/2026-11-02T10-02-30-000Z_s3.jsonl" // read before s1 in path order
	history := []string{compaction1, readReply, resultAt, harnessCallSmall1}
	session := func(header string, own ...string) *fstest.MapFile {
		return file(slices.Concat([]string{header}, history, own)...)
	}
	cases := []struct {
		name     string
		sessions fstest.MapFS
		want     counted
	}{
		{
			name:     "the session that started first keeps the history",
			sessions: fstest.MapFS{mainSessionPath: session(header1), forkPath: session(lateForkHeader, forkReply)},
			want:     counted{[]string{"s1/e4", "s1/e9", "s3/f1"}, []string{"s1/call_01"}, 1},
		},
		{
			name: "a fork of a fork adds only its own work",
			sessions: fstest.MapFS{
				mainSessionPath: session(header1), forkPath: session(lateForkHeader, forkReply),
				"a.jsonl": session(laterForkHeader, forkReply, laterForkReply),
			},
			want: counted{[]string{"s1/e4", "s1/e9", "s3/f1", "s4/f2"}, []string{"s1/call_01"}, 1},
		},
		{
			name:     "a fork keeps the history when the original is gone",
			sessions: fstest.MapFS{forkPath: session(lateForkHeader, forkReply)},
			want:     counted{[]string{"s3/e4", "s3/e9", "s3/f1"}, []string{"s3/call_01"}, 1},
		},
		{
			name: "the same entry ID at another time is not a copy",
			sessions: fstest.MapFS{
				mainSessionPath: file(header1, assistantLarge1),
				forkPath:        file(lateForkHeader, strings.Replace(assistantLarge1, "10:00:30", "10:00:31", 1)),
			},
			want: counted{requests: []string{"s1/e4", "s3/e4"}},
		},
		{
			name: "entries without an ID are never copies",
			sessions: fstest.MapFS{
				mainSessionPath: file(header1, assistantWithoutID),
				forkPath:        file(lateForkHeader, assistantWithoutID),
			},
			want: counted{requests: []string{"s1/", "s3/"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entries, err := omp.ReadSessions(tc.sessions, usage.Period{})
			assert.NoError(t, err)

			got := counted{compactions: len(entries.Compactions)}
			for _, r := range entries.Requests {
				got.requests = append(got.requests, r.SessionID+"/"+r.EntryID)
			}
			for _, call := range entries.ToolCalls {
				got.toolCalls = append(got.toolCalls, call.SessionID+"/"+call.ID)
				assert.NotZero(t, call.Result)
			}
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestReadSessionsForkedHistoryStillPrecedesTheForksOwnReply(t *testing.T) {
	// The fork's own reply neither starts a session nor follows a counted
	// reply, so it has no start-up prompt and no growth to measure.
	sessions := fstest.MapFS{
		mainSessionPath:   file(header1, assistantLarge1WithSnapshot),
		secondSessionPath: file(lateForkHeader, assistantLarge1WithSnapshot, forkReply),
	}
	got, err := omp.ReadSessions(sessions, usage.Period{})
	assert.NoError(t, err)

	assert.Equal(t, 2, len(got.Requests))
	own := got.Requests[1]
	assert.Equal(t, "f1", own.EntryID)
	assert.False(t, own.FirstAssistant)
	assert.True(t, own.AfterContextBreak)
}

func TestReadSessionsSkipsAHeaderWithoutID(t *testing.T) {
	sessions := fstest.MapFS{mainSessionPath: file(headerWithoutID, assistantLarge1, harnessCallSmall1, compaction1)}
	got, err := omp.ReadSessions(sessions, usage.Period{})
	assert.NoError(t, err)
	assert.Equal(t, omp.Entries{}, got)
}

func TestReadSessionsRejectsConflictingSessionIDs(t *testing.T) {
	long := longToolResult(bufio.MaxScanTokenSize + 1)
	cases := []struct {
		name  string
		files fstest.MapFS
	}{
		{"different requests", fstest.MapFS{
			mainSessionPath:   file(header1, assistantLarge1),
			secondSessionPath: file(header1, harnessCallSmall1),
		}},
		{"repeated header in the same file", fstest.MapFS{
			"a.jsonl": file(header1, assistantLarge1, header1, assistantLarge1),
		}},
		{"a longer second file", fstest.MapFS{
			"a.jsonl": file(header1, assistantLarge1),
			"b.jsonl": file(header1, assistantLarge1, assistantLarge2),
		}},
		{"a shorter second file", fstest.MapFS{
			"a.jsonl": file(header1, assistantLarge1, assistantLarge2),
			"b.jsonl": file(header1, assistantLarge1),
		}},
		{"same size, different ignored bytes before the header", fstest.MapFS{
			"a.jsonl": file(`{"type":"title","title":"a"}`, header1, assistantLarge1),
			"b.jsonl": file(`{"type":"title","title":"b"}`, header1, assistantLarge1),
		}},
		{"a different unfinished tail after a long common prefix", fstest.MapFS{
			"a.jsonl": unterminated(header1, long, assistantLarge1, "a"),
			"b.jsonl": unterminated(header1, long, assistantLarge1, "b"),
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Both histories may look identical inside the report period.
			for _, period := range []usage.Period{{}, {From: nov2At("10:03:00.000")}} {
				got, err := omp.ReadSessions(tc.files, period)
				assert.Error(t, err)
				assert.Contains(t, err.Error(), `duplicate session ID "s1"`)
				assert.Zero(t, got)
			}
		})
	}
}

func TestReadSessionsSurfacesCopyComparisonErrors(t *testing.T) {
	sessions := failingFS{
		MapFS: fstest.MapFS{
			"a.jsonl": file(header1, assistantLarge1),
			"b.jsonl": file(header1, assistantLarge1),
		},
		path: "b.jsonl", after: int64(len(header1 + "\n")),
	}
	got, err := omp.ReadSessions(sessions, usage.Period{})
	assert.IsError(t, err, errDiskRead)
	assert.Zero(t, got)
}
