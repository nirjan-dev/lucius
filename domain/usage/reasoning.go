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
		requests int
		cost     NanoUSD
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
		groups[k] = group
	}

	rows := make([]ReasoningTotals, 0, len(groups))
	for k, group := range groups {
		n := NanoUSD(group.requests)
		mean := group.cost / n
		if group.cost%n*2 >= n {
			mean++
		}
		rows = append(rows, ReasoningTotals{
			Model: k.model, Effort: k.effort, Requests: group.requests,
			Cost: group.cost, CostPerRequest: mean,
		})
	}
	slices.SortFunc(rows, func(a, b ReasoningTotals) int {
		if a.Model != b.Model {
			return cmp.Compare(a.Model, b.Model)
		}
		return cmp.Compare(slices.Index(effortOrder, a.Effort), slices.Index(effortOrder, b.Effort))
	})
	return rows
}
