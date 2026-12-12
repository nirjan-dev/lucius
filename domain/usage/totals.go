package usage

import (
	"cmp"
	"slices"
)

// Totals sums requests per model. Rows come ordered by cost, then total
// tokens, then model name.
func Totals(requests Requests) ([]ModelTotals, error) {

	modelRequestsMap := map[string]*ModelTotals{}

	for _, request := range requests {
		modelTotalForRequest, exists := modelRequestsMap[request.Model]

		if !exists {
			modelTotalForRequest = &ModelTotals{
				Model: request.Model,
			}
		}

		modelTotalForRequest.Requests++
		modelTotalForRequest.Input += request.Input
		modelTotalForRequest.Output += request.Output
		modelTotalForRequest.CacheRead += request.CacheRead
		modelTotalForRequest.CacheWrite += request.CacheWrite
		modelTotalForRequest.Cost += request.Cost

		modelRequestsMap[request.Model] = modelTotalForRequest
	}

	modelTotals := []ModelTotals{}

	for model, modelTotalRequest := range modelRequestsMap {
		prompt := modelTotalRequest.Input + modelTotalRequest.CacheRead + modelTotalRequest.CacheWrite
		modelTotals = append(modelTotals, ModelTotals{
			Model:        model,
			Requests:     modelTotalRequest.Requests,
			Input:        modelTotalRequest.Input,
			Output:       modelTotalRequest.Output,
			CacheRead:    modelTotalRequest.CacheRead,
			CacheWrite:   modelTotalRequest.CacheWrite,
			TotalTokens:  prompt + modelTotalRequest.Output,
			Cost:         modelTotalRequest.Cost,
			CacheHitRate: basisPoints(modelTotalRequest.CacheRead, prompt),
		})
	}

	slices.SortFunc(modelTotals, func(a, b ModelTotals) int {
		return cmp.Or(
			cmp.Compare(b.Cost, a.Cost),
			cmp.Compare(b.TotalTokens, a.TotalTokens),
			cmp.Compare(a.Model, b.Model),
		)
	})
	return modelTotals, nil
}

// basisPoints is part ÷ whole rounded to the nearest basis point, using only
// integers; zero when whole is zero.
func basisPoints(part, whole int64) BasisPoints {
	if whole == 0 {
		return 0
	}
	return BasisPoints((part*20_000 + whole) / (2 * whole))
}
