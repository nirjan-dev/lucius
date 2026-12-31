// Package usage is the report's vocabulary: what Lucius tells a user about
// requests and tokens, independent of how the report is delivered.
package usage

import "time"

// NanoUSD is an amount of US dollars in billionths, so sums stay exact.
type NanoUSD int64

// BasisPoints is a rate in hundredths of a percent: 10000 is 100%.
type BasisPoints int64

// ModelTotals is one model's summed requests and tokens, as the report shows them.
type ModelTotals struct {
	Model       string
	Requests    int
	Input       int64
	Output      int64
	CacheRead   int64
	CacheWrite  int64
	TotalTokens int64 // input + output + cache read + cache write
	// Cost is API-equivalent: what the harness priced the requests at, not
	// what a subscription charges.
	Cost NanoUSD
	// CacheHitRate is cache read ÷ prompt tokens (input + cache read + cache
	// write), computed from the totals and rounded to the nearest basis point.
	CacheHitRate BasisPoints
}

// ToolTotals counts calls to one tool across all sessions in the period.
type ToolTotals struct {
	Tool            string
	Calls           int
	Results         int
	KnownOutcomes   int // results with an explicit success or failure
	Errors          int
	ErrorRate       *BasisPoints // errors per known outcome; nil if none are known
	MarkedUnhelpful int
}

// RequestEndReason describes why a request ended, not whether its task succeeded.
type RequestEndReason string

const (
	FinishedReason       RequestEndReason = "finished"
	RequestedToolsReason RequestEndReason = "requested_tools"
	TokenLimitReason     RequestEndReason = "token_limit"
	FailedReason         RequestEndReason = "failed"
	InterruptedReason    RequestEndReason = "interrupted"
	UnknownReason        RequestEndReason = "unknown"
)

// RequestEndReasonTotals counts one model's assistant requests that ended for the same reason.
type RequestEndReasonTotals struct {
	Model    string
	Reason   RequestEndReason
	Requests int
	Share    BasisPoints // of this model's assistant requests in the period
}

// ReasoningTotals groups a model's requests by recorded reasoning effort.
// Unknown means the level was not recorded; empty identifies harness calls.
type ReasoningTotals struct {
	Model            string
	Effort           Effort
	Requests         int
	Cost             NanoUSD
	CostPerRequest   NanoUSD
	MeasuredRequests int
	ReasoningTokens  *int64       // nil when no request reported a count
	ReasoningShare   *BasisPoints // of measured requests' output; nil if no such output
}

// Report is what a user learns from Lucius, whichever way it is delivered.
type Report struct {
	Models            []ModelTotals
	Period            Period
	Context           ContextTotals
	HarnessCalls      []HarnessCallTotals
	Tools             []ToolTotals
	RequestEndReasons []RequestEndReasonTotals
	Reasoning         []ReasoningTotals
	SessionGroups     SessionGroups
	Sessions          []SessionTotals
	Findings          Findings
}

// Period is the span of time a report covers: requests that finished at or
// after From and before To. A nil end is open, so an all-time report has
// neither.
type Period struct {
	From *time.Time
	To   *time.Time
}
