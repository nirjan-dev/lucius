package usage

import (
	"cmp"
	"slices"
)

// RequestEndReasonsOf groups assistant requests by model, then orders each
// model's end reasons by descending count and ascending reason code.
func RequestEndReasonsOf(requests []Request) []RequestEndReasonTotals {
	type key struct {
		model  string
		reason RequestEndReason
	}
	counts := make(map[key]int)
	for i := range requests {
		r := &requests[i]
		if r.Purpose == "" {
			counts[key{r.Model, r.EndReason}]++
		}
	}

	rows := make([]RequestEndReasonTotals, 0, len(counts))
	for k, count := range counts {
		rows = append(rows, RequestEndReasonTotals{Model: k.model, Reason: k.reason, Requests: count})
	}
	slices.SortFunc(rows, func(a, b RequestEndReasonTotals) int {
		return cmp.Or(
			cmp.Compare(a.Model, b.Model),
			cmp.Compare(b.Requests, a.Requests),
			cmp.Compare(a.Reason, b.Reason),
		)
	})

	// Each model divides its own 10,000 basis points in report order.
	var parts []int64
	for first := 0; first < len(rows); {
		parts = parts[:0]
		end := first
		for end < len(rows) && rows[end].Model == rows[first].Model {
			parts = append(parts, int64(rows[end].Requests))
			end++
		}
		for i, share := range sharesOf(parts) {
			rows[first+i].Share = share
		}
		first = end
	}
	return rows
}
