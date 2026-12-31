package usage

// FindingKind names the rule behind a finding.
type FindingKind string

const (
	CostlyFeaturesKind    FindingKind = "costly_features"
	LongConversationsKind FindingKind = "long_conversations"
	DominantSessionsKind  FindingKind = "dominant_sessions"
	HeavyOverheadKind     FindingKind = "heavy_overhead"
	FailedRequestsKind    FindingKind = "failed_requests"
)

// Findings is what the rules concluded from a report. A rule that is in
// neither list had enough evidence and stayed below its limit.
type Findings struct {
	Found    []Finding
	Unjudged []Unjudged
}

// Finding is a claim about the period with the numbers behind it: exactly one
// of the kinds below.
//
//sumtype:decl
type Finding interface {
	Kind() FindingKind
	finding()
}

// CostlyFeatures are the harness features that each take a large share of
// cost, most expensive first.
type CostlyFeatures struct {
	Features []CostlyFeature
}

type CostlyFeature struct {
	PurposeTotals
	Share   BasisPoints // of the period's cost
	Setting string      // the harness setting that turns it off; empty if unknown
}

// LongConversations means most prompt tokens are in large requests that are
// mostly Messages.
type LongConversations struct {
	Above100k         SizeBand
	MessagesShare     BasisPoints // of prompts with a context composition
	SessionsAbove100k int         // sessions whose peak prompt is above 100,000 tokens
	Sessions          int
	Compactions       int
	Setting           string // the harness setting that compacts earlier; empty if unknown
}

// DominantSessions are the sessions whose own cost is a large share of the
// period's cost, most expensive first.
type DominantSessions struct {
	Sessions []DominantSession
}

type DominantSession struct {
	Session  Session
	Requests int
	Cost     NanoUSD
	Share    BasisPoints // of the period's cost
}

// HeavyOverhead means tool definitions and instructions fill a large share of
// prompts. All shares are of prompts with a context composition.
type HeavyOverhead struct {
	Share                 BasisPoints
	ToolDefinitionsShare  BasisPoints
	InstructionsShare     BasisPoints
	MeanTokensPerRequest  int64
	RequestsWithBreakdown int
}

// FailedRequests are the models whose assistant requests often fail, by name.
type FailedRequests struct {
	Models []FailingModel
}

type FailingModel struct {
	Model    string
	Failed   int
	Requests int // assistant requests, however they ended
	Share    BasisPoints
}

func (CostlyFeatures) Kind() FindingKind    { return CostlyFeaturesKind }
func (LongConversations) Kind() FindingKind { return LongConversationsKind }
func (DominantSessions) Kind() FindingKind  { return DominantSessionsKind }
func (HeavyOverhead) Kind() FindingKind     { return HeavyOverheadKind }
func (FailedRequests) Kind() FindingKind    { return FailedRequestsKind }

func (CostlyFeatures) finding()    {}
func (LongConversations) finding() {}
func (DominantSessions) finding()  {}
func (HeavyOverhead) finding()     {}
func (FailedRequests) finding()    {}

// Unjudged is a rule without enough evidence to say anything.
type Unjudged struct {
	Kind FindingKind
	Gap  EvidenceGap
}

// EvidenceGap is what a rule was missing, with the minimum it needs.
type EvidenceGap struct {
	Reason GapReason
	Needs  int // sessions, requests or percent; 0 for NoCost
}

type GapReason string

const (
	TooFewSessions     GapReason = "too_few_sessions"
	TooFewRequests     GapReason = "too_few_requests" // no model has enough
	TooFewCompositions GapReason = "too_few_compositions"
	NoCost             GapReason = "no_cost"
)

// HarnessSettings names the settings a recommendation can point to.
type HarnessSettings struct {
	// TurnOff returns the setting that turns a feature off, or "" if unknown.
	TurnOff func(purpose string) string
	// CompactEarlier is the setting that makes compaction start earlier.
	CompactEarlier string
}

// The limits are starting points chosen by judgement, not research results.
const (
	costlyFeatureLimit    BasisPoints = 500
	longConversationLimit BasisPoints = 5000
	dominantSessionLimit  BasisPoints = 2500
	heavyOverheadLimit    BasisPoints = 2500
	failedRequestLimit    BasisPoints = 1000

	minSessions           = 5
	minSessionsToCompare  = 10
	minRequestsPerModel   = 50
	minCompositionPercent = 80 // of prompt tokens, leaving out harness calls
)

// FindingsOf applies every rule to a report's totals. Both lists follow the
// order of the rules below.
func FindingsOf(r *Report, settings HarnessSettings) Findings {
	var findings Findings
	add := func(kind FindingKind, finding Finding, gap EvidenceGap) {
		switch {
		case gap.Reason != "":
			findings.Unjudged = append(findings.Unjudged, Unjudged{Kind: kind, Gap: gap})
		case finding != nil:
			findings.Found = append(findings.Found, finding)
		}
	}
	var cost NanoUSD
	for i := range r.Models {
		cost += r.Models[i].Cost
	}

	finding, gap := costlyFeatures(r, cost, settings.TurnOff)
	add(CostlyFeaturesKind, finding, gap)
	finding, gap = longConversations(r, settings.CompactEarlier)
	add(LongConversationsKind, finding, gap)
	finding, gap = dominantSessions(r, cost)
	add(DominantSessionsKind, finding, gap)
	finding, gap = heavyOverhead(r)
	add(HeavyOverheadKind, finding, gap)
	finding, gap = failedRequests(r)
	add(FailedRequestsKind, finding, gap)
	return findings
}

func costlyFeatures(r *Report, cost NanoUSD, turnOff func(string) string) (Finding, EvidenceGap) {
	if gap := costGap(r, cost, minSessions); gap.Reason != "" {
		return nil, gap
	}
	var features []CostlyFeature
	for _, category := range r.HarnessCalls {
		if category.Category != FeatureCategory {
			continue
		}
		for _, p := range category.Purposes {
			if reaches(int64(p.Cost), int64(cost), costlyFeatureLimit) {
				features = append(features, CostlyFeature{
					PurposeTotals: p, Share: basisPoints(int64(p.Cost), int64(cost)), Setting: turnOff(p.Purpose),
				})
			}
		}
	}
	if len(features) == 0 {
		return nil, EvidenceGap{}
	}
	return CostlyFeatures{Features: features}, EvidenceGap{}
}

func longConversations(r *Report, compactEarlier string) (Finding, EvidenceGap) {
	if gap := compositionGap(r); gap.Reason != "" {
		return nil, gap
	}
	c := &r.Context
	if !reaches(c.Above100k.PromptTokens, c.PromptTokens, longConversationLimit) ||
		c.Messages.Tokens <= max(c.ToolDefinitions.Tokens, c.Instructions.Tokens) {
		return nil, EvidenceGap{}
	}
	above := 0
	for i := range r.Sessions {
		if peak := r.Sessions[i].PeakPromptTokens; peak != nil && *peak > above100kLimit {
			above++
		}
	}
	return LongConversations{
		Above100k:         c.Above100k,
		MessagesShare:     basisPoints(c.Messages.Tokens, composedTokens(c)),
		SessionsAbove100k: above,
		Sessions:          len(r.Sessions),
		Compactions:       c.Compactions.Count,
		Setting:           compactEarlier,
	}, EvidenceGap{}
}

func dominantSessions(r *Report, cost NanoUSD) (Finding, EvidenceGap) {
	if gap := costGap(r, cost, minSessionsToCompare); gap.Reason != "" {
		return nil, gap
	}
	var dominant []DominantSession
	for i := range r.Sessions {
		s := &r.Sessions[i]
		if reaches(int64(s.Cost), int64(cost), dominantSessionLimit) {
			dominant = append(dominant, DominantSession{
				Session: s.Session, Requests: s.Requests, Cost: s.Cost, Share: basisPoints(int64(s.Cost), int64(cost)),
			})
		}
	}
	if len(dominant) == 0 {
		return nil, EvidenceGap{}
	}
	return DominantSessions{Sessions: dominant}, EvidenceGap{}
}

func heavyOverhead(r *Report) (Finding, EvidenceGap) {
	if gap := compositionGap(r); gap.Reason != "" {
		return nil, gap
	}
	c := &r.Context
	overhead, composed := c.ToolDefinitions.Tokens+c.Instructions.Tokens, composedTokens(c)
	if !reaches(overhead, composed, heavyOverheadLimit) {
		return nil, EvidenceGap{}
	}
	return HeavyOverhead{
		Share:                 basisPoints(overhead, composed),
		ToolDefinitionsShare:  basisPoints(c.ToolDefinitions.Tokens, composed),
		InstructionsShare:     basisPoints(c.Instructions.Tokens, composed),
		MeanTokensPerRequest:  overhead / int64(c.Messages.Requests),
		RequestsWithBreakdown: c.Messages.Requests,
	}, EvidenceGap{}
}

// End reasons arrive grouped by model.
func failedRequests(r *Report) (Finding, EvidenceGap) {
	var failing []FailingModel
	judged := false
	rows := r.RequestEndReasons
	for first := 0; first < len(rows); {
		model := FailingModel{Model: rows[first].Model}
		end := first
		for ; end < len(rows) && rows[end].Model == model.Model; end++ {
			model.Requests += rows[end].Requests
			if rows[end].Reason == FailedReason {
				model.Failed += rows[end].Requests
			}
		}
		first = end
		if model.Requests < minRequestsPerModel {
			continue
		}
		judged = true
		if reaches(int64(model.Failed), int64(model.Requests), failedRequestLimit) {
			model.Share = basisPoints(int64(model.Failed), int64(model.Requests))
			failing = append(failing, model)
		}
	}
	switch {
	case !judged:
		return nil, EvidenceGap{Reason: TooFewRequests, Needs: minRequestsPerModel}
	case len(failing) == 0:
		return nil, EvidenceGap{}
	}
	return FailedRequests{Models: failing}, EvidenceGap{}
}

func costGap(r *Report, cost NanoUSD, sessions int) EvidenceGap {
	switch {
	case len(r.Sessions) < sessions:
		return EvidenceGap{Reason: TooFewSessions, Needs: sessions}
	case cost <= 0:
		return EvidenceGap{Reason: NoCost}
	}
	return EvidenceGap{}
}

func compositionGap(r *Report) EvidenceGap {
	c := &r.Context
	switch {
	case len(r.Sessions) < minSessions:
		return EvidenceGap{Reason: TooFewSessions, Needs: minSessions}
	case !reaches(composedTokens(c), c.PromptTokens-c.HarnessCalls.Tokens, minCompositionPercent*100):
		return EvidenceGap{Reason: TooFewCompositions, Needs: minCompositionPercent}
	}
	return EvidenceGap{}
}

// composedTokens are the prompt tokens of requests with a composition.
func composedTokens(c *ContextTotals) int64 {
	return c.ToolDefinitions.Tokens + c.Instructions.Tokens + c.Messages.Tokens
}

// reaches compares exactly, so a share that only rounds up to the limit
// doesn't reach it. No share of nothing reaches a limit.
func reaches(part, whole int64, limit BasisPoints) bool {
	return whole > 0 && part*10_000 >= whole*int64(limit)
}
