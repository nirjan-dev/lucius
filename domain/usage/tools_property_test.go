package usage_test

import (
	"reflect"
	"testing"

	"pgregory.net/rapid"

	"github.com/nirjan-dev/lucius/domain/usage"
)

func TestPropertyToolsCountEachCallOnceInAnyOrder(t *testing.T) {
	// Repeated names, tied counts and missing names must all survive grouping.
	names := rapid.SampledFrom([]string{"read", "grep", "Read", "task", ""})
	results := rapid.SampledFrom([]*usage.ToolResult{
		nil, {}, {MarkedUnhelpful: true}, {IsError: new(true)}, {IsError: new(false)},
		{IsError: new(true), MarkedUnhelpful: true}, {IsError: new(false), MarkedUnhelpful: true},
	})
	calls := rapid.SliceOfN(rapid.Custom(func(t *rapid.T) usage.ToolCall {
		return usage.ToolCall{Name: names.Draw(t, "name"), Result: results.Draw(t, "result")}
	}), 0, 50)
	rapid.Check(t, func(t *rapid.T) {
		input := calls.Draw(t, "calls")
		rows := usage.ToolsOf(input)
		var count, returned, missing int
		for _, call := range input {
			if call.Result == nil {
				missing++
			}
		}
		for _, row := range rows {
			count += row.Calls
			returned += row.Results
		}
		if count != len(input) || returned+missing != count {
			t.Fatalf("%d calls (%d missing results) yielded %d calls and %d results", len(input), missing, count, returned)
		}
		shuffled := rapid.Permutation(input).Draw(t, "shuffled")
		if got := usage.ToolsOf(shuffled); !reflect.DeepEqual(rows, got) {
			t.Fatalf("order changed tools: %+v, shuffled: %+v", rows, got)
		}
	})
}
