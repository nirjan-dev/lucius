package usage

import (
	"cmp"
	"slices"
)

// Totals sums requests per model. Rows come ordered by cost, then total
// tokens, then model name.
func Totals(requests []Request) []ModelTotals {

	totalsByModel := map[string]*ModelTotals{}

	for _, request := range requests {
		modelTotalForRequest, exists := totalsByModel[request.Model]

		if !exists {
			modelTotalForRequest = &ModelTotals{
				Model: request.Model,
			}
			totalsByModel[request.Model] = modelTotalForRequest
		}

		modelTotalForRequest.Requests++
		modelTotalForRequest.Input += request.Input
		modelTotalForRequest.Output += request.Output
		modelTotalForRequest.CacheRead += request.CacheRead
		modelTotalForRequest.CacheWrite += request.CacheWrite
		modelTotalForRequest.Cost += request.Cost

	}

	modelTotals := []ModelTotals{}

	for _, modelTotal := range totalsByModel {
		prompt := modelTotal.Input + modelTotal.CacheRead + modelTotal.CacheWrite
		modelTotal.TotalTokens = prompt + modelTotal.Output
		modelTotal.CacheHitRate = basisPoints(modelTotal.CacheRead, prompt)
		modelTotals = append(modelTotals, *modelTotal)
	}

	slices.SortFunc(modelTotals, func(a, b ModelTotals) int {
		return cmp.Or(
			cmp.Compare(b.Cost, a.Cost),
			cmp.Compare(b.TotalTokens, a.TotalTokens),
			cmp.Compare(a.Model, b.Model),
		)
	})
	return modelTotals
}

// basisPoints is part ÷ whole rounded to the nearest basis point, using only
// integers; zero when whole is zero.
func basisPoints(part, whole int64) BasisPoints {
	if whole == 0 {
		return 0
	}
	return BasisPoints((part*20_000 + whole) / (2 * whole))
}
