package usage

import (
	"cmp"
	"slices"
)

// Unmeasured assistant effort and harness calls follow the recorded levels.
var effortOrder = []Effort{"off", "minimal", "low", "medium", "high", "xhigh", "max", "persistent", "unknown", ""}

// ReasoningOf separates harness calls from assistant requests even when
// the same model handles both and no effort was recorded.
func ReasoningOf(requests []Request) []ReasoningTotals {
	type key struct {
		model  string
		effort Effort
	}
	type totals struct {
		requests       int
		cost           NanoUSD
		measured       int
		reasoning      int64
		measuredOutput int64
	}
	groups := make(map[key]totals)
	for i := range requests {
		r := &requests[i]
		k := key{model: r.Model}
		if r.Purpose == "" {
			k.effort = cmp.Or(r.Effort, "unknown")
		}
		group := groups[k]
		group.requests++
		group.cost += r.Cost
		if r.ReasoningTokens != nil {
			group.measured++
			group.reasoning += *r.ReasoningTokens
			group.measuredOutput += r.Output
		}
		groups[k] = group
	}

	rows := make([]ReasoningTotals, 0, len(groups))
	for k, group := range groups {
		n := NanoUSD(group.requests)
		mean := group.cost / n
		if group.cost%n*2 >= n {
			mean++
		}
		row := ReasoningTotals{
			Model: k.model, Effort: k.effort, Requests: group.requests,
			Cost: group.cost, CostPerRequest: mean, MeasuredRequests: group.measured,
		}
		if group.measured > 0 {
			row.ReasoningTokens = new(group.reasoning)
		}
		if group.measuredOutput > 0 {
			row.ReasoningShare = new(basisPoints(group.reasoning, group.measuredOutput))
		}
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(a, b ReasoningTotals) int {
		if a.Model != b.Model {
			return cmp.Compare(a.Model, b.Model)
		}
		return cmp.Compare(slices.Index(effortOrder, a.Effort), slices.Index(effortOrder, b.Effort))
	})
	return rows
}
