package usage

import (
	"cmp"
	"slices"
)

// ContextTotals is the context section of a report: where every prompt token
// in the period went, as five categories that add up to PromptTokens, plus the
// compactions in the period.
type ContextTotals struct {
	// ToolDefinitions, Instructions and Messages hold the prompt tokens of
	// requests with a context composition. The first two are the harness's
	// estimates; Messages is what remains of those requests' prompts.
	ToolDefinitions ContextPart
	Instructions    ContextPart
	Messages        ContextPart
	// HarnessCalls holds the prompt tokens of harness calls, which the
	// harness never splits into parts.
	HarnessCalls ContextPart
	// Unknown holds the prompt tokens of the other requests without a
	// composition, such as aborted ones.
	Unknown ContextPart
	// PromptTokens is input + cache read + cache write of every request in
	// the period, as the provider counted them.
	PromptTokens int64
	// RequestsOverestimated counts the requests whose estimated tool
	// definitions and instructions exceed their prompt, so their Messages is
	// negative.
	RequestsOverestimated int
	// Above100k and Above200k hold the requests, harness calls included,
	// with more than 100,000 and more than 200,000 prompt tokens. Every
	// request above 200k is also above 100k.
	Above100k   SizeBand
	Above200k   SizeBand
	Compactions CompactionTotals
}

// SizeBand is the requests whose prompt is above a size, with their prompt
// tokens and cost. Share is PromptTokens ÷ ContextTotals.PromptTokens,
// rounded to the nearest basis point; bands overlap, so their shares don't
// add up to 10000.
type SizeBand struct {
	Requests     int
	PromptTokens int64
	Share        BasisPoints
	Cost         NanoUSD
}

// add counts one request in this band.
func (b *SizeBand) add(prompt int64, cost NanoUSD) {
	b.Requests++
	b.PromptTokens += prompt
	b.Cost += cost
}

// The limits of the size bands: a band holds prompts of more than its limit.
const (
	above100kLimit = 100_000
	above200kLimit = 200_000
)

// ContextOf works out the context section from requests and compactions.
func ContextOf(requests []Request, compactions []Compaction) ContextTotals {
	contextTotals := ContextTotals{}

	for _, request := range requests {
		// Every request's prompt lands in exactly one category below, so the
		// five categories add up to PromptTokens.
		prompt := request.PromptTokens()
		contextTotals.PromptTokens += prompt

		// The bands look at every request's whole prompt, whatever its
		// category.
		if prompt > above100kLimit {
			contextTotals.Above100k.add(prompt, request.Cost)
		}
		if prompt > above200kLimit {
			contextTotals.Above200k.add(prompt, request.Cost)
		}

		if request.Purpose != "" {
			contextTotals.HarnessCalls.add(prompt)
			continue
		}

		if request.Composition == nil {
			contextTotals.Unknown.add(prompt)
			continue
		}

		composition := request.Composition
		messages := prompt - composition.ToolDefinitions - composition.Instructions
		if messages < 0 {
			contextTotals.RequestsOverestimated++
		}
		contextTotals.ToolDefinitions.add(composition.ToolDefinitions)
		contextTotals.Instructions.add(composition.Instructions)
		contextTotals.Messages.add(messages)
	}

	// The order of this list is the order ties are broken in.
	categories := []*ContextPart{
		&contextTotals.ToolDefinitions,
		&contextTotals.Instructions,
		&contextTotals.Messages,
		&contextTotals.HarnessCalls,
		&contextTotals.Unknown,
	}
	// Only Messages can be negative, when overestimated requests outweigh
	// the rest. Its tokens stay as they are, but it takes share 0, so the
	// other categories share the 10000.
	tokens := make([]int64, len(categories))
	for i, category := range categories {
		tokens[i] = max(category.Tokens, 0)
	}
	for i, share := range sharesOfPrompt(tokens) {
		categories[i].Share = share
	}
	contextTotals.Above100k.Share = basisPoints(contextTotals.Above100k.PromptTokens, contextTotals.PromptTokens)
	contextTotals.Above200k.Share = basisPoints(contextTotals.Above200k.PromptTokens, contextTotals.PromptTokens)

	for _, compaction := range compactions {
		contextTotals.Compactions.Count++
		contextTotals.Compactions.TokensBefore += compaction.TokensBefore
		contextTotals.Compactions.TokensAfter += compaction.TokensAfter
	}

	return contextTotals
}

// sharesOfPrompt gives each category of prompt tokens its share of the whole,
// so the shares add up to exactly 10000 basis points whenever there are
// tokens, and are all zero when there are none. It uses largest remainder:
// each share is tokens × 10000 ÷ total rounded down; the leftover basis points
// then go one each to the categories with the largest remainders, and a tie
// goes to the earlier category. Shares come back in the order of parts. No
// part may be negative.
func sharesOfPrompt(parts []int64) []BasisPoints {
	var total int64
	for _, tokens := range parts {
		total += tokens
	}
	shares := make([]BasisPoints, len(parts))
	if total == 0 {
		return shares
	}

	remainders := make([]int64, len(parts))
	leftover := int64(10_000)
	for i, tokens := range parts {
		shares[i] = BasisPoints(tokens * 10_000 / total)
		remainders[i] = tokens * 10_000 % total
		leftover -= int64(shares[i])
	}

	// Indexes of parts, largest remainder first; the stable sort keeps
	// tied parts in their original order.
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

// ContextPart is one category of prompt tokens, with the requests that
// contributed to it. Share is Tokens ÷ ContextTotals.PromptTokens by largest
// remainder: every category's share is rounded down, then the leftover basis
// points go to the categories with the largest remainders, so the five shares
// add up to 10000 whenever there are prompt tokens.
type ContextPart struct {
	Tokens   int64
	Share    BasisPoints
	Requests int
}

// add counts one request's tokens in this category.
func (p *ContextPart) add(tokens int64) {
	p.Tokens += tokens
	p.Requests++
}

// CompactionTotals counts the compactions in a period, with their tokens
// before and after summed as the harness recorded them. For omp, before is
// the provider's count and after is omp's estimate.
type CompactionTotals struct {
	Count        int
	TokensBefore int64
	TokensAfter  int64
}
