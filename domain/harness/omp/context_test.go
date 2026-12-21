package omp_test

import (
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/harness/omp"
	"github.com/nirjan-dev/lucius/domain/usage"
)

func TestReportCountsCopiedCompactionOnce(t *testing.T) {
	sessions := fstest.MapFS{
		mainSessionPath:      file(title, header1, compaction1),
		"copy/renamed.jsonl": file(title, header1, compaction1),
	}
	got, err := omp.Report(sessions, usage.Period{From: nov2At("10:02:20.000")})
	assert.NoError(t, err)
	assert.Equal(t, usage.CompactionTotals{Count: 1, TokensBefore: 4650, TokensAfter: 1200}, got.Context.Compactions)
}

func TestReportContext(t *testing.T) {
	oneHarnessCall := usage.ContextTotals{
		HarnessCalls: usage.ContextPart{Tokens: 600, Share: 10000, Requests: 1},
		PromptTokens: 600,
	}

	cases := []struct {
		name     string
		sessions fs.FS
		period   usage.Period // all time when zero
		want     usage.ContextTotals
	}{
		{
			// The snapshot's toolSchemaTokens are the tool definitions, the
			// rest of its nonMessageTokens are the instructions, and what's
			// left of the prompt (input + cache read + cache write) is
			// messages. The numbers give exact shares, so a wrong split shows
			// up in the tokens rather than in rounding.
			name:     "a request's snapshot becomes its context composition",
			sessions: fstest.MapFS{mainSessionPath: file(header1, assistantLarge1WithSnapshot)},
			want: usage.ContextTotals{
				ToolDefinitions: usage.ContextPart{Tokens: 2200, Share: 5000, Requests: 1},
				Instructions:    usage.ContextPart{Tokens: 1320, Share: 3000, Requests: 1},
				Messages:        usage.ContextPart{Tokens: 880, Share: 2000, Requests: 1},
				PromptTokens:    4400,
			},
		},
		{
			// toolSchemaTokens 0 is a snapshot that says "no tool definitions",
			// not a missing snapshot: the request still has a composition, and
			// counts in all three parts. 2500 and 500 of 3000 are 8333.33 and
			// 1666.67; the leftover basis point goes to messages (.67).
			name:     "a snapshot with no tool schemas is still a composition",
			sessions: fstest.MapFS{mainSessionPath: file(header1, assistantMedium1NoToolSchemas)},
			want: usage.ContextTotals{
				ToolDefinitions: usage.ContextPart{Tokens: 0, Share: 0, Requests: 1},
				Instructions:    usage.ContextPart{Tokens: 2500, Share: 8333, Requests: 1},
				Messages:        usage.ContextPart{Tokens: 500, Share: 1667, Requests: 1},
				PromptTokens:    3000,
			},
		},
		{
			name:     "a request without a snapshot is Unknown",
			sessions: fstest.MapFS{mainSessionPath: file(header1, assistantLarge1Aborted)},
			want: usage.ContextTotals{
				Unknown:      usage.ContextPart{Tokens: 300, Share: 10000, Requests: 1},
				PromptTokens: 300,
			},
		},
		{
			name:     "a harness call goes to Harness calls",
			sessions: fstest.MapFS{mainSessionPath: file(header1, harnessCallSmall1)},
			want:     oneHarnessCall,
		},
		{
			name:     "a harness call with no purpose field still goes to Harness calls",
			sessions: fstest.MapFS{mainSessionPath: file(header1, harnessCallWithoutPurpose)},
			want:     oneHarnessCall,
		},
		{
			name:     "a harness call with an empty purpose still goes to Harness calls",
			sessions: fstest.MapFS{mainSessionPath: file(header1, harnessCallWithPurpose(""))},
			want:     oneHarnessCall,
		},
		{
			// A compaction is not a request: it adds no prompt tokens.
			name:     "a compaction is counted with omp's tokens before and after",
			sessions: fstest.MapFS{mainSessionPath: file(header1, compaction1)},
			want: usage.ContextTotals{
				Compactions: usage.CompactionTotals{Count: 1, TokensBefore: 4650, TokensAfter: 1200},
			},
		},
		{
			name:     "a compaction whose token count isn't a number is skipped",
			sessions: fstest.MapFS{mainSessionPath: file(header1, compaction1, compactionTextTokens)},
			want: usage.ContextTotals{
				Compactions: usage.CompactionTotals{Count: 1, TokensBefore: 4650, TokensAfter: 1200},
			},
		},
		{
			name:     "a compaction before the session header is skipped",
			sessions: fstest.MapFS{mainSessionPath: file(compaction1, header1)},
			want:     usage.ContextTotals{},
		},
		{
			// The request at 10:00:30 and the harness call at 10:02:10 are
			// before the period; the compaction at 10:02:20 is inside it.
			name:     "a compaction counts by its entry's time",
			sessions: fstest.MapFS{mainSessionPath: file(header1, assistantLarge1WithSnapshot, harnessCallSmall1, compaction1)},
			period:   usage.Period{From: nov2At("10:02:15.000")},
			want: usage.ContextTotals{
				Compactions: usage.CompactionTotals{Count: 1, TokensBefore: 4650, TokensAfter: 1200},
			},
		},
		{
			// The same session up to 10:02:15: the request and the harness call
			// count, the compaction doesn't. 2200, 1320, 880 and 600 of 5000
			// are exactly 44%, 26.4%, 17.6% and 12%.
			name:     "a compaction after the period is left out",
			sessions: fstest.MapFS{mainSessionPath: file(header1, assistantLarge1WithSnapshot, harnessCallSmall1, compaction1)},
			period:   usage.Period{To: nov2At("10:02:15.000")},
			want: usage.ContextTotals{
				ToolDefinitions: usage.ContextPart{Tokens: 2200, Share: 4400, Requests: 1},
				Instructions:    usage.ContextPart{Tokens: 1320, Share: 2640, Requests: 1},
				Messages:        usage.ContextPart{Tokens: 880, Share: 1760, Requests: 1},
				HarnessCalls:    usage.ContextPart{Tokens: 600, Share: 1200, Requests: 1},
				PromptTokens:    5000,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := omp.Report(tc.sessions, tc.period)
			assert.NoError(t, err)
			assert.Equal(t, tc.want, got.Context)
		})
	}
}
