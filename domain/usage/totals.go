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

// sharesOf divides 10,000 basis points among nonnegative parts by largest
// remainder. Earlier parts win ties. If all parts are zero, so are the shares.
func sharesOf(parts []int64) []BasisPoints {
	var total int64
	for _, part := range parts {
		total += part
	}
	shares := make([]BasisPoints, len(parts))
	if total == 0 {
		return shares
	}

	remainders := make([]int64, len(parts))
	leftover := int64(10_000)
	for i, part := range parts {
		shares[i] = BasisPoints(part * 10_000 / total)
		remainders[i] = part * 10_000 % total
		leftover -= int64(shares[i])
	}
	if leftover == 0 {
		return shares
	}

	byRemainder := make([]int, len(parts))
	for i := range byRemainder {
		byRemainder[i] = i
	}
	slices.SortStableFunc(byRemainder, func(a, b int) int {
		return cmp.Compare(remainders[b], remainders[a])
	})
	for _, i := range byRemainder[:leftover] {
		shares[i]++
	}
	return shares
}

// basisPoints is part ÷ whole rounded to the nearest basis point, using only
// integers; zero when whole is zero.
func basisPoints(part, whole int64) BasisPoints {
	if whole == 0 {
		return 0
	}
	return BasisPoints((part*20_000 + whole) / (2 * whole))
}
