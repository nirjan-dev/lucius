package omp_test

import (
	"bufio"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/harness/omp"
	"github.com/nirjan-dev/lucius/domain/usage"
)

func TestReport(t *testing.T) {
	cases := []struct {
		name     string
		sessions fstest.MapFS
		want     usage.Report
	}{
		{
			name:     "one request",
			sessions: fstest.MapFS{mainSessionPath: file(header1, assistantLarge1)},
			want: usage.Report{Models: []usage.ModelTotals{
				{Model: "acme/large-1", Requests: 1, Input: 1000, Output: 200, CacheRead: 3000, CacheWrite: 400},
			}},
		},
		{
			name:     "one request, different counts",
			sessions: fstest.MapFS{mainSessionPath: file(header1, assistantLarge2)},
			want: usage.Report{Models: []usage.ModelTotals{
				{Model: "acme/large-1", Requests: 1, Input: 500, Output: 100, CacheRead: 4000, CacheWrite: 50},
			}},
		},
		{
			name:     "files that are not sessions are ignored",
			sessions: withNotSessions(fstest.MapFS{mainSessionPath: file(header1, assistantLarge2)}),
			want: usage.Report{Models: []usage.ModelTotals{
				{Model: "acme/large-1", Requests: 1, Input: 500, Output: 100, CacheRead: 4000, CacheWrite: 50},
			}},
		},
		{
			name:     "a line over the scanner limit does not hide later requests",
			sessions: fstest.MapFS{mainSessionPath: file(header1, longToolResult(bufio.MaxScanTokenSize+1), assistantLarge2)},
			want: usage.Report{Models: []usage.ModelTotals{
				{Model: "acme/large-1", Requests: 1, Input: 500, Output: 100, CacheRead: 4000, CacheWrite: 50},
			}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := omp.Report(tc.sessions)
			assert.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

// file is a session file made of lines, each ending in "\n".
func file(lines ...string) *fstest.MapFile {
	return &fstest.MapFile{Data: []byte(strings.Join(lines, "\n") + "\n")}
}

// withNotSessions adds every file in notSessions to sessions.
func withNotSessions(sessions fstest.MapFS) fstest.MapFS {
	for path, data := range notSessions {
		sessions[path] = &fstest.MapFile{Data: []byte(data)}
	}
	return sessions
}
