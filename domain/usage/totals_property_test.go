package usage_test

import (
	"reflect"
	"testing"

	"pgregory.net/rapid"

	"github.com/nirjan-dev/lucius/domain/usage"
)

// Every request, token and nano-dollar that goes in comes out in some row:
// nothing is lost and nothing is invented.
func TestPropertyTotalsKeepEveryRequest(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		requests := requestsGen().Draw(t, "requests")
		rows := usage.Totals(requests)

		// One bucket per side; grouping by model plays no part here.
		var in, out usage.ModelTotals
		for _, r := range requests {
			in.Requests++
			in.Input += r.Input
			in.Output += r.Output
			in.CacheRead += r.CacheRead
			in.CacheWrite += r.CacheWrite
			in.Cost += r.Cost
		}
		for _, row := range rows {
			out.Requests += row.Requests
			out.Input += row.Input
			out.Output += row.Output
			out.CacheRead += row.CacheRead
			out.CacheWrite += row.CacheWrite
			out.Cost += row.Cost
		}

		if in != out {
			t.Fatalf("sums differ\nrequests: %+v\nrows:     %+v", in, out)
		}
	})
}

// The order requests arrive in never changes the report.
func TestPropertyTotalsIgnoreRequestOrder(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		requests := requestsGen().Draw(t, "requests")
		shuffled := rapid.Permutation(requests).Draw(t, "shuffled")

		if a, b := usage.Totals(requests), usage.Totals(shuffled); !reflect.DeepEqual(a, b) {
			t.Fatalf("order changed the totals\noriginal: %+v\nshuffled: %+v", a, b)
		}
	})
}
