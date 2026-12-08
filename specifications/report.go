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
			{Model: "acme/large-1",
				Requests:   1,
				Input:      1000,
				Output:     200,
				CacheRead:  3000,
				CacheWrite: 400,
			},
		},
	}
	assert.Equal(t, want, got)
}
