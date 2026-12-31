package usage

// Effort is the reasoning level the harness recorded, not a token count.
type Effort string

// Request is one model call inside a Session, with its tokens and cost.
type Request struct {
	SessionID       string
	EntryID         string // the harness's ID for this entry, not its parent
	Model           string
	EndReason       RequestEndReason // empty for harness calls
	Effort          Effort           // empty when unrecorded or not applicable
	Input           int64
	Output          int64
	ReasoningTokens *int64 // included in Output; nil when unmeasured
	CacheRead       int64
	CacheWrite      int64
	Cost            NanoUSD // API-equivalent, as the harness priced it
	// Composition is nil when the harness recorded none for this request.
	Composition *Composition
	// Purpose is what a harness call was for, such as "title"; empty for the
	// session's own requests.
	Purpose string
	// FirstAssistant marks the session's first non-harness request in file
	// order, before any period filter is applied.
	FirstAssistant bool
	// AfterContextBreak marks the next assistant request after a compaction
	// or an assistant request that isn't counted in this session: outside the
	// report period, or copied from another session.
	AfterContextBreak bool
	// FirstAfterUserPrompt marks the first assistant request after a user
	// prompt, even if that request has no context composition.
	FirstAfterUserPrompt bool
}

// PromptTokens is everything the request sent the model: input + cache read +
// cache write, as the provider counted them.
func (r Request) PromptTokens() int64 {
	return r.Input + r.CacheRead + r.CacheWrite
}

// Composition is how a Request's prompt divides, as the harness estimated it.
// Messages is not stored: it is what remains of the prompt (input + cache
// read + cache write) after these two parts.
type Composition struct {
	ToolDefinitions int64
	Instructions    int64
}

// messages can be negative when the harness overestimates the other parts.
func (c *Composition) messages(prompt int64) int64 {
	return prompt - c.ToolDefinitions - c.Instructions
}

// Compaction is the point where the harness shrank a session's context, with
// tokens before and after as the harness recorded them.
type Compaction struct {
	TokensBefore int64
	TokensAfter  int64
}
