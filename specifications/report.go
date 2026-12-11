package specifications

import (
	"embed"
	"io/fs"
	"testing"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/usage"
)

//go:embed testdata
var testdata embed.FS

type Lucius interface {
	Ship(sessions fs.FS) error
	Report() (usage.Report, error)
}

func ReportSpecification(t *testing.T, lucius Lucius) {
	t.Helper()

	sessions, err := fs.Sub(testdata, "testdata/omp/happy-path/sessions")
	assert.NoError(t, err)

	err = lucius.Ship(sessions)
	assert.NoError(t, err)

	got, err := lucius.Report()
	assert.NoError(t, err)

	want := usage.Report{
		Models: []usage.ModelTotals{
			{Model: "acme/large-1", Requests: 4, Input: 5300, Output: 1350, CacheRead: 13800, CacheWrite: 5200},
			{Model: "acme/medium-1", Requests: 3, Input: 3300, Output: 950, CacheRead: 5500, CacheWrite: 13800},
			{Model: "acme/small-1", Requests: 3, Input: 4100, Output: 140, CacheRead: 0, CacheWrite: 0},
		},
	}
	assert.Equal(t, want, got)
}
