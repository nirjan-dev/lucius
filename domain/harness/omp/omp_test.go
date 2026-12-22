package omp_test

import (
	"bufio"
	"errors"
	"io"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"testing/iotest"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/harness/omp"
	"github.com/nirjan-dev/lucius/domain/usage"
)

func TestReport(t *testing.T) {
	cases := []struct {
		name     string
		sessions fs.FS
		want     usage.Report // only Models is compared; TestReportContext covers Context
		wantErr  error        // checked with errors.Is; want is ignored when set
	}{
		{
			name:     "one request",
			sessions: fstest.MapFS{mainSessionPath: file(header1, assistantLarge1)},
			want: usage.Report{Models: []usage.ModelTotals{
				{Model: "acme/large-1", Requests: 1, Input: 1000, Output: 200, CacheRead: 3000, CacheWrite: 400, TotalTokens: 4600, Cost: 14_000_000, CacheHitRate: 6818},
			}},
		},
		{
			name:     "one request, different counts",
			sessions: fstest.MapFS{mainSessionPath: file(header1, assistantLarge2)},
			want: usage.Report{Models: []usage.ModelTotals{
				{Model: "acme/large-1", Requests: 1, Input: 500, Output: 100, CacheRead: 4000, CacheWrite: 50, TotalTokens: 4650, Cost: 7_312_500, CacheHitRate: 8791},
			}},
		},
		{
			name:     "files that are not sessions are ignored",
			sessions: withNotSessions(fstest.MapFS{mainSessionPath: file(header1, assistantLarge2)}),
			want: usage.Report{Models: []usage.ModelTotals{
				{Model: "acme/large-1", Requests: 1, Input: 500, Output: 100, CacheRead: 4000, CacheWrite: 50, TotalTokens: 4650, Cost: 7_312_500, CacheHitRate: 8791},
			}},
		},
		{
			name:     "a line over the scanner limit does not hide later requests",
			sessions: fstest.MapFS{mainSessionPath: file(header1, longToolResult(bufio.MaxScanTokenSize+1), assistantLarge2)},
			want: usage.Report{Models: []usage.ModelTotals{
				{Model: "acme/large-1", Requests: 1, Input: 500, Output: 100, CacheRead: 4000, CacheWrite: 50, TotalTokens: 4650, Cost: 7_312_500, CacheHitRate: 8791},
			}},
		},
		{
			name:     "same model twice in one file",
			sessions: fstest.MapFS{mainSessionPath: file(header1, assistantLarge1, assistantLarge2)},
			want: usage.Report{
				Models: []usage.ModelTotals{
					{
						Model:        "acme/large-1",
						Requests:     2,
						Input:        1500,
						Output:       300,
						CacheRead:    7000,
						CacheWrite:   450,
						TotalTokens:  9250,
						Cost:         usage.NanoUSD(21_312_500),
						CacheHitRate: usage.BasisPoints(7821),
					},
				},
			},
		},
		{
			name: "same model across two files",
			sessions: fstest.MapFS{
				mainSessionPath:   file(header1, assistantLarge1),
				secondSessionPath: file(header2, assistantLarge2),
			},
			want: usage.Report{Models: []usage.ModelTotals{
				{Model: "acme/large-1", Requests: 2, Input: 1500, Output: 300, CacheRead: 7000, CacheWrite: 450, TotalTokens: 9250, Cost: 21_312_500, CacheHitRate: 7821},
			}},
		},
		{
			// large-1 first: it costs more ($0.014 against $0.00405).
			name:     "two models in one file",
			sessions: fstest.MapFS{mainSessionPath: file(header1, assistantLarge1, assistantMedium1)},
			want: usage.Report{Models: []usage.ModelTotals{
				{Model: "acme/large-1", Requests: 1, Input: 1000, Output: 200, CacheRead: 3000, CacheWrite: 400, TotalTokens: 4600, Cost: 14_000_000, CacheHitRate: 6818},
				{Model: "acme/medium-1", Requests: 1, Input: 700, Output: 150, CacheRead: 2000, CacheWrite: 300, TotalTokens: 3150, Cost: 4_050_000, CacheHitRate: 6667},
			}},
		},
		{
			name:     "empty folder",
			sessions: fstest.MapFS{},
			want:     usage.Report{Models: []usage.ModelTotals{}},
		},
		{
			name: "the edit log adds nothing",
			sessions: fstest.MapFS{
				mainSessionPath: file(header1, assistantLarge1),
				editLogPath:     &fstest.MapFile{Data: []byte(editLog)},
			},
			want: onlyLarge1,
		},
		{
			name:     "an unterminated last line is ignored, even when complete",
			sessions: fstest.MapFS{mainSessionPath: unterminated(header1, assistantLarge1, assistantLarge2)},
			want:     onlyLarge1,
		},
		{
			name:     "a cut-off last line is ignored without an error",
			sessions: fstest.MapFS{mainSessionPath: unterminated(header1, assistantLarge1, truncated)},
			want:     onlyLarge1,
		},
		{
			name:     "a user prompt and a tool result are not requests",
			sessions: fstest.MapFS{mainSessionPath: file(header1, userAt, assistantLarge1, resultAt)},
			want:     onlyLarge1,
		},
		{
			name:     "a request whose token count isn't a number is skipped",
			sessions: fstest.MapFS{mainSessionPath: file(header1, assistantLarge1, assistantTextInput)},
			want:     onlyLarge1,
		},
		{
			name:     "a malformed line mid-file is skipped",
			sessions: fstest.MapFS{mainSessionPath: file(header1, notJSON, assistantLarge1)},
			want:     onlyLarge1,
		},
		{
			name: "lines that are not requests are skipped",
			sessions: fstest.MapFS{mainSessionPath: file(
				title, header1, modelChg, thinking, user, assistantLarge1, untimedToolStart, result,
			)},
			want: onlyLarge1,
		},
		{
			name:     "a .jsonl without a session header adds nothing",
			sessions: fstest.MapFS{mainSessionPath: file(header1, assistantLarge1), secondSessionPath: file(assistantMedium1)},
			want:     onlyLarge1,
		},
		{
			name:     "a session whose header has no timestamp adds nothing",
			sessions: fstest.MapFS{mainSessionPath: file(header1, assistantLarge1), secondSessionPath: file(header2NoTimestamp, assistantMedium1)},
			want:     onlyLarge1,
		},
		{
			name:     "a session whose header timestamp is not a time adds nothing",
			sessions: fstest.MapFS{mainSessionPath: file(header1, assistantLarge1), secondSessionPath: file(header2BadTimestamp, assistantMedium1)},
			want:     onlyLarge1,
		},
		{
			name:     "a read error is returned if a file can't be read",
			sessions: failingFS{MapFS: fstest.MapFS{mainSessionPath: file(header1, assistantLarge1, assistantLarge2)}, path: mainSessionPath, after: int64(len(header1 + "\n" + assistantLarge1 + "\n"))},
			wantErr:  errDiskRead,
		},
		{
			name:     "a harness call counts under its own model",
			sessions: fstest.MapFS{mainSessionPath: file(header1, assistantLarge1, harnessCallSmall1)},
			want:     onlyLarge1AndThenHarnessCallSmall1,
		},
		{
			name: "three copies contribute one reply and one harness call",
			sessions: fstest.MapFS{
				"a.jsonl": file(title, header1, longToolResult(bufio.MaxScanTokenSize+1), assistantLarge1, harnessCallSmall1),
				"b.jsonl": file(title, header1, longToolResult(bufio.MaxScanTokenSize+1), assistantLarge1, harnessCallSmall1),
				"c.jsonl": file(title, header1, longToolResult(bufio.MaxScanTokenSize+1), assistantLarge1, harnessCallSmall1),
			},
			want: onlyLarge1AndThenHarnessCallSmall1,
		},
		{
			name:     "a harness call before the session header is skipped",
			sessions: fstest.MapFS{mainSessionPath: file(harnessCallSmall1, header1, assistantLarge1)},
			want:     onlyLarge1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := omp.Report(tc.sessions, usage.Period{})
			if tc.wantErr != nil {
				assert.IsError(t, err, tc.wantErr)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tc.want.Models, got.Models)
			// assert.Equal shows a nil slice the same as an empty one, so
			// check that difference on its own.
			assert.Equal(t, tc.want.Models == nil, got.Models == nil, "Models is nil")
		})
	}
}

// file is a session file made of lines, each ending in "\n".
func file(lines ...string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(strings.Join(lines, "\n") + "\n")}
}

// unterminated is a session file whose last line has no "\n" yet, as when
// omp is still writing it.
func unterminated(lines ...string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(strings.Join(lines, "\n"))}
}

// onlyLarge1 is the report for a session holding just assistantLarge1.
var onlyLarge1 = usage.Report{Models: []usage.ModelTotals{
	{Model: "acme/large-1", Requests: 1, Input: 1000, Output: 200, CacheRead: 3000, CacheWrite: 400, TotalTokens: 4600, Cost: 14_000_000, CacheHitRate: 6818},
}}

var onlyLarge1AndThenHarnessCallSmall1 = usage.Report{Models: append([]usage.ModelTotals{}, onlyLarge1.Models[0], usage.ModelTotals{
	Model:        "acme/small-1",
	Requests:     1,
	Input:        600,
	Output:       20,
	TotalTokens:  620,
	Cost:         700_000,
	CacheHitRate: 0,
})}

// withNotSessions adds every file in notSessions to sessions.
func withNotSessions(sessions fstest.MapFS) fstest.MapFS {
	for path, data := range notSessions {
		sessions[path] = &fstest.MapFile{Data: []byte(data)}
	}
	return sessions
}

// errDiskRead is the error failingFS returns.
var errDiskRead = errors.New("disk read failed")

// failingFS serves files like its MapFS, except that reading the file at
// path fails with errDiskRead after the first after bytes, as a disk error
// or a vanished network mount would.
type failingFS struct {
	fstest.MapFS
	path  string
	after int64
}

func (f failingFS) Open(name string) (fs.File, error) {
	file, err := f.MapFS.Open(name)
	if err != nil || name != f.path {
		return file, err
	}
	return failingFile{File: file, r: io.MultiReader(io.LimitReader(file, f.after), iotest.ErrReader(errDiskRead))}, nil
}

type failingFile struct {
	fs.File
	r io.Reader
}

func (f failingFile) Read(p []byte) (int, error) { return f.r.Read(p) }
