package specifications

import (
	"embed"
	"io/fs"
	"testing"

	"github.com/alecthomas/assert/v2"
)

//go:embed testdata
var testdata embed.FS

type Lucius interface {
	Ship(sessions fs.FS) error
	Report() (Report, error)
}

// ModelUsage is one model's requests and tokens, as the report shows them.
type ModelUsage struct {
	Model      string
	Requests   int
	Input      int64
	Output     int64
	CacheRead  int64
	CacheWrite int64
}

// Report is what a user learns from Lucius, whichever way it is delivered.
type Report struct {
	Models []ModelUsage
}

func ReportSpecification(t *testing.T, lucius Lucius) {
	t.Helper()

	sessions, err := fs.Sub(testdata, "testdata/omp/happy-path/sessions")
	assert.NoError(t, err)

	err = lucius.Ship(sessions)
	assert.NoError(t, err)

	got, err := lucius.Report()
	assert.NoError(t, err)

	want := Report{
		[]ModelUsage{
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
