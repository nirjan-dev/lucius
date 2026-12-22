package usage_test

import (
	"slices"
	"testing"

	"pgregory.net/rapid"

	"github.com/nirjan-dev/lucius/domain/usage"
)

func TestPropertyToolsCountEachCallOnceInAnyOrder(t *testing.T) {
	// Repeated names, tied counts and missing names must all survive grouping.
	names := rapid.SampledFrom([]string{"read", "grep", "Read", "task", ""})
	calls := rapid.SliceOfN(rapid.Map(names, func(name string) usage.ToolCall {
		return usage.ToolCall{Name: name}
	}), 0, 50)
	rapid.Check(t, func(t *rapid.T) {
		input := calls.Draw(t, "calls")
		rows := usage.ToolsOf(input)
		var count int
		for _, row := range rows {
			count += row.Calls
		}
		if count != len(input) {
			t.Fatalf("%d calls yielded %d in totals: %+v", len(input), count, rows)
		}
		shuffled := rapid.Permutation(input).Draw(t, "shuffled")
		if got := usage.ToolsOf(shuffled); !slices.Equal(rows, got) {
			t.Fatalf("order changed tools: %+v, shuffled: %+v", rows, got)
		}
	})
}
