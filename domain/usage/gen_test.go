package usage_test

import (
	"pgregory.net/rapid"

	"github.com/nirjan-dev/lucius/domain/usage"
)

// models is deliberately short, so generated requests often share a model
// and the summing and ordering code gets exercised.
var models = []string{"acme/large-1", "acme/medium-1", "acme/small-1"}

// requestGen generates one Request. Ranges are small on purpose: counts stay
// far from int64 overflow, and costs come in whole cents (10 million
// nano-dollars), so two models often tie on cost and the token and name
// tie-breaks get tested too.
func requestGen() *rapid.Generator[usage.Request] {
	return rapid.Custom(func(t *rapid.T) usage.Request {
		return usage.Request{
			Model:      rapid.SampledFrom(models).Draw(t, "model"),
			Input:      rapid.Int64Range(0, 10_000).Draw(t, "input"),
			Output:     rapid.Int64Range(0, 10_000).Draw(t, "output"),
			CacheRead:  rapid.Int64Range(0, 10_000).Draw(t, "cacheRead"),
			CacheWrite: rapid.Int64Range(0, 10_000).Draw(t, "cacheWrite"),
			Cost:       usage.NanoUSD(rapid.Int64Range(0, 5).Draw(t, "cents") * 10_000_000),
		}
	})
}

// requestsGen generates up to 50 requests, including none.
func requestsGen() *rapid.Generator[[]usage.Request] {
	return rapid.SliceOfN(requestGen(), 0, 50)
}
