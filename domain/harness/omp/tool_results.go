package omp

import "github.com/nirjan-dev/lucius/domain/usage"

// toolRecords groups one session's declarations and results by non-empty
// call ID, in file order. A result can precede its declaration.
type toolRecords map[string][]toolRecord

type toolRecord struct {
	name   string
	index  int               // position in Entries.ToolCalls, or -1 for excluded declarations
	result *usage.ToolResult // nil for declarations
}

func (records toolRecords) match(calls []usage.ToolCall) {
	for _, group := range records {
		if len(group) < 2 {
			continue
		}
		if compatibleNames(group) {
			matchPairs(calls, group)
			continue
		}

		// A reused ID can refer to unrelated tools. Only exact names
		// distinguish their histories; an unnamed record cannot pick one.
		byName := make(map[string][]toolRecord)
		for _, record := range group {
			if record.name != "" {
				byName[record.name] = append(byName[record.name], record)
			}
		}
		for _, history := range byName {
			matchPairs(calls, history)
		}
	}
}

// An omitted name neither contradicts a known one nor rules out a duplicate.
func compatibleNames(group []toolRecord) bool {
	var name string
	for _, record := range group {
		if record.name == "" {
			continue
		}
		if name != "" && name != record.name {
			return false
		}
		name = record.name
	}
	return true
}

// A unique pair works in either order. For repeated calls to the same tool,
// only a single declaration followed by a single result is unambiguous.
// Never pick a winner among overlapping calls or competing results.
func matchPairs(calls []usage.ToolCall, history []toolRecord) {
	if len(history) == 2 && history[0].result != nil {
		history[0], history[1] = history[1], history[0]
	}
	if history[0].result != nil {
		return
	}
	for len(history) > 0 {
		declarations := 0
		for declarations < len(history) && history[declarations].result == nil {
			declarations++
		}
		end := declarations
		for end < len(history) && history[end].result != nil {
			end++
		}
		if declarations == 1 && end == 2 && history[0].index >= 0 {
			calls[history[0].index].Result = history[1].result
		}
		history = history[end:]
	}
}
