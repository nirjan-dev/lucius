package omp_test

import (
	"testing"
	"testing/fstest"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/harness/omp"
	"github.com/nirjan-dev/lucius/domain/usage"
)

func TestOMPReport(t *testing.T) {
	t.Run("gets model totals from given file with only assistantLarge1 model request", func(t *testing.T) {

		sessions := fstest.MapFS{"sessions/--srv-dev-shop--/a.jsonl": {Data: []byte(header1 + "\n" + assistantLarge1 + "\n")}}

		got, err := omp.Report(sessions)
		assert.NoError(t, err)

		want := usage.Report{
			Models: []usage.ModelTotals{
				{
					Model:      "acme/large-1",
					Requests:   1,
					Input:      1000,
					Output:     200,
					CacheRead:  3000,
					CacheWrite: 400,
				},
			},
		}

		assert.Equal(t, want, got)

	})

	t.Run("gets model totals from given file with only assistantLarge2 model request", func(t *testing.T) {

		sessions := fstest.MapFS{"sessions/--srv-dev-shop--/a.jsonl": {Data: []byte(header1 + "\n" + assistantLarge2 + "\n")}}

		got, err := omp.Report(sessions)
		assert.NoError(t, err)

		want := usage.Report{
			Models: []usage.ModelTotals{
				{
					Model:      "acme/large-1",
					Requests:   1,
					Input:      500,
					Output:     100,
					CacheRead:  4000,
					CacheWrite: 50,
				},
			},
		}
		t.Logf("got this value back: %v", got)
		assert.Equal(t, want, got)

	})
}
