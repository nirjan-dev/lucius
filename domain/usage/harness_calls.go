package usage

import (
	"cmp"
	"slices"
)

// HarnessCallCategory groups purposes that serve the same kind of work.
type HarnessCallCategory string

const (
	FeatureCategory     HarnessCallCategory = "feature"
	ToolCategory        HarnessCallCategory = "tool"
	MaintenanceCategory HarnessCallCategory = "maintenance"
	UnknownCategory     HarnessCallCategory = "unknown"
)

// HarnessCallTotals is one category's spend, broken down by purpose.
type HarnessCallTotals struct {
	Category     HarnessCallCategory
	Requests     int
	PromptTokens int64
	Cost         NanoUSD
	Purposes     []PurposeTotals
}

// PurposeTotals is the usage of harness calls made for one purpose.
type PurposeTotals struct {
	Purpose      string
	Requests     int
	PromptTokens int64
	Cost         NanoUSD
}

// HarnessCallsOf groups harness calls by category and purpose. Both levels
// sort by descending cost, then descending prompt tokens, then name ascending.
func HarnessCallsOf(requests []Request, categoryOf func(string) HarnessCallCategory) []HarnessCallTotals {
	byPurpose := make(map[string]*PurposeTotals)
	for _, request := range requests {
		if request.Purpose == "" {
			continue
		}
		p := byPurpose[request.Purpose]
		if p == nil {
			p = &PurposeTotals{Purpose: request.Purpose}
			byPurpose[request.Purpose] = p
		}
		p.Requests++
		p.PromptTokens += request.PromptTokens()
		p.Cost += request.Cost
	}

	byCategory := make(map[HarnessCallCategory]*HarnessCallTotals)
	for _, p := range byPurpose {
		category := categoryOf(p.Purpose)
		c := byCategory[category]
		if c == nil {
			c = &HarnessCallTotals{Category: category}
			byCategory[category] = c
		}
		c.Purposes = append(c.Purposes, *p)
		c.Requests += p.Requests
		c.PromptTokens += p.PromptTokens
		c.Cost += p.Cost
	}

	totals := make([]HarnessCallTotals, 0, len(byCategory))
	for _, c := range byCategory {
		slices.SortFunc(c.Purposes, func(a, b PurposeTotals) int {
			return cmp.Or(
				cmp.Compare(b.Cost, a.Cost),
				cmp.Compare(b.PromptTokens, a.PromptTokens),
				cmp.Compare(a.Purpose, b.Purpose),
			)
		})
		totals = append(totals, *c)
	}
	slices.SortFunc(totals, func(a, b HarnessCallTotals) int {
		return cmp.Or(
			cmp.Compare(b.Cost, a.Cost),
			cmp.Compare(b.PromptTokens, a.PromptTokens),
			cmp.Compare(a.Category, b.Category),
		)
	})
	return totals
}
