package omp

import (
	"cmp"
	"encoding/json"
	"math"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/nirjan-dev/lucius/domain/usage"
)

// sessionEntry is a line of an omp session file that Lucius reads: exactly
// one of the kinds below. Each kind declares only the fields omp writes for
// it, and none can hold text, so prompts, replies and tool output are never
// decoded.
//
//sumtype:decl
type sessionEntry interface{ sessionEntry() }

// sessionHeader is the line that starts a session (type "session").
type sessionHeader struct {
	ID             string
	CWD            string
	ParentSession  string
	ForkTrigger    string
	ContinuationOf string
}

// sessionInit reads only the agent definition name from a session_init line.
type sessionInit struct {
	Agent string
}

// thinkingLevelChange records the selected level, even when configured is "auto".
type thinkingLevelChange struct {
	ThinkingLevel string
}

func (change thinkingLevelChange) effort() usage.Effort {
	switch change.ThinkingLevel {
	case "off", "minimal", "low", "medium", "high", "xhigh", "max", "persistent":
		return usage.Effort(change.ThinkingLevel)
	default:
		return ""
	}
}

// userPrompt needs only the role and timestamp already read from the envelope.
type userPrompt struct{}

// assistantReply is a request the session made (type "message", role
// "assistant").
type assistantReply struct {
	ID      string
	Message struct {
		Provider        string
		Model           string
		StopReason      stopReason
		Content         assistantContent
		Usage           entryUsage
		ContextSnapshot *contextSnapshot // nil on aborted and failed replies
	}
}

// toolResultEntry deliberately has no field for output or error text.
type toolResultEntry struct {
	Message struct {
		ToolCallID string
		ToolName   string
		IsError    resultFlag
		Useless    resultFlag
		Details    mcpDetails
	}
}

// Missing or malformed flags must not turn a result into a success
// or discard its other fields.
type resultFlag struct {
	known bool
	value bool
}

func (f *resultFlag) UnmarshalJSON(data []byte) error {
	switch string(data) {
	case "true":
		*f = resultFlag{known: true, value: true}
	case "false":
		*f = resultFlag{known: true}
	default:
		*f = resultFlag{}
	}
	return nil
}

// Preserve block positions, not message text or arguments. A reply with
// non-array content still contributes its request and usage.
type assistantContent []assistantBlock

func (c *assistantContent) UnmarshalJSON(data []byte) error {
	if data[0] != '[' {
		return nil
	}
	return json.Unmarshal(data, (*[]assistantBlock)(c))
}

type assistantBlock struct {
	isToolCall bool
	id, name   string
	skill      string
}

func (b *assistantBlock) UnmarshalJSON(data []byte) error {
	var block struct{ Type, ID, Name string }
	if err := json.Unmarshal(data, &block); err != nil || block.Type != "toolCall" {
		return nil // An unrelated or malformed block cannot hide its neighbours.
	}
	*b = assistantBlock{isToolCall: true, id: block.ID, name: block.Name}
	if block.Name == "read" {
		b.skill = readSkill(data)
	}
	return nil
}

// Keep only the end reason, never an arbitrary label. A malformed stop reason
// must not discard the request's usage.
type stopReason struct {
	endReason usage.RequestEndReason
}

func (r *stopReason) UnmarshalJSON(data []byte) error {
	var label string
	if err := json.Unmarshal(data, &label); err != nil {
		label = ""
	}
	switch label {
	case "stop":
		r.endReason = usage.FinishedReason
	case "toolUse":
		r.endReason = usage.RequestedToolsReason
	case "length":
		r.endReason = usage.TokenLimitReason
	case "error":
		r.endReason = usage.FailedReason
	case "aborted":
		r.endReason = usage.InterruptedReason
	default:
		r.endReason = usage.UnknownReason
	}
	return nil
}

// harnessCall is a request omp made for itself (type "model_usage").
type harnessCall struct {
	ID       string
	Purpose  string // a label omp writes, such as "title"
	Provider string
	Model    string
	Usage    entryUsage
}

// compactionEntry is a point where omp shrank the session's context (type
// "compaction").
type compactionEntry struct {
	TokensBefore int64
	TokensAfter  int64
}

func (sessionHeader) sessionEntry()       {}
func (sessionInit) sessionEntry()         {}
func (thinkingLevelChange) sessionEntry() {}
func (userPrompt) sessionEntry()          {}
func (assistantReply) sessionEntry()      {}
func (toolResultEntry) sessionEntry()     {}
func (harnessCall) sessionEntry()         {}
func (compactionEntry) sessionEntry()     {}

// entryKey identifies an entry across session files: a fork copies earlier
// entries with their IDs and times. The ID is empty if omp recorded none.
type entryKey struct {
	id string
	at time.Time // UTC, so equal times are equal keys
}

// envelope is the part of every line that says which kind it is, which entry
// it is and when omp wrote it.
type envelope struct {
	Type      string
	ID        string
	Timestamp time.Time
	Message   struct{ Role string }
}

// decodeEntry reads a line as the kind its envelope names, with the line's
// ID and time. ok is false for kinds Lucius doesn't read, for lines without a
// usable time, and for lines that aren't valid for their kind.
func decodeEntry(line []byte) (entry sessionEntry, key entryKey, ok bool) {
	var e envelope
	if json.Unmarshal(line, &e) != nil || e.Timestamp.IsZero() {
		return nil, entryKey{}, false
	}
	key = entryKey{id: e.ID, at: e.Timestamp.UTC()}
	switch {
	case e.Type == "session":
		entry, ok = decodeAs[sessionHeader](line)
	case e.Type == "session_init":
		entry, ok = decodeAs[sessionInit](line)
	case e.Type == "thinking_level_change":
		entry, ok = decodeAs[thinkingLevelChange](line)
		if !ok {
			// A malformed change still ends the previous level.
			return thinkingLevelChange{}, key, true
		}
	case e.Type == "message" && e.Message.Role == "user":
		return userPrompt{}, key, true
	case e.Type == "message" && e.Message.Role == "assistant":
		entry, ok = decodeAs[assistantReply](line)
	case e.Type == "message" && e.Message.Role == "toolResult":
		entry, ok = decodeAs[toolResultEntry](line)
	case e.Type == "model_usage":
		entry, ok = decodeAs[harnessCall](line)
	case e.Type == "compaction":
		entry, ok = decodeAs[compactionEntry](line)
	}
	return entry, key, ok
}

// decodeAs reads a line as the kind T.
func decodeAs[T sessionEntry](line []byte) (sessionEntry, bool) {
	var kind T
	if err := json.Unmarshal(line, &kind); err != nil {
		return nil, false
	}
	return kind, true
}

// settings are the omp settings a recommendation can point to.
var settings = usage.HarnessSettings{
	TurnOff:        turnOffSetting,
	CompactEarlier: "compaction.thresholdTokens",
}

func turnOffSetting(purpose string) string {
	switch purpose {
	case "composer-prediction":
		return "composer.predictions: false"
	case "recap":
		return "recap.enabled: false"
	case "job-widget", "job-caption":
		return "async.widgets: false"
	}
	return ""
}

// session takes its identity and start time from the header, not the file path.
func (h sessionHeader) session(at time.Time) usage.Session {
	project := path.Base(path.Clean(h.CWD))
	if project == "." || project == "/" {
		project = ""
	}
	kind := usage.MainSessionKind
	if h.ForkTrigger == "task" {
		kind = usage.SubagentSessionKind
	}
	return usage.Session{ID: h.ID, Project: project, Kind: kind, StartedAt: at.UTC()}
}

// A legacy parent link needs a session_init to establish delegation. Forks
// and continuations can inherit an init without being subagents themselves.
func (h sessionHeader) legacyParent() bool {
	return h.ParentSession != "" && h.ForkTrigger == "" && h.ContinuationOf == ""
}

func (i sessionInit) applyTo(s *usage.Session, legacyParent bool) {
	if legacyParent {
		s.Kind = usage.SubagentSessionKind
	}
	if s.Kind == usage.SubagentSessionKind {
		s.Agent = cmp.Or(s.Agent, i.Agent)
	}
}

// assistantPosition describes the next reply in file order, before period filtering.
type assistantPosition struct {
	firstInSession       bool
	afterContextBreak    bool
	firstAfterUserPrompt bool
}

// request is the reply in domain terms, with its context composition.
func (r assistantReply) request(sessionID string, position assistantPosition, effort usage.Effort) usage.Request {
	request := toRequest(sessionID, r.ID, r.Message.Provider, r.Message.Model, r.Message.Usage)
	request.Effort = effort
	request.EndReason = cmp.Or(r.Message.StopReason.endReason, usage.UnknownReason)
	request.FirstAssistant = position.firstInSession
	request.AfterContextBreak = position.afterContextBreak
	request.FirstAfterUserPrompt = position.firstAfterUserPrompt
	request.Composition = r.Message.ContextSnapshot.composition()
	return request
}

// Excluded declarations still participate in matching: their results
// must not be attributed to a retry inside the period.
func (r *assistantReply) appendToolCalls(calls []usage.ToolCall, sessionID string, at time.Time, records toolRecords, count bool) []usage.ToolCall {
	for i, block := range r.Message.Content {
		if !block.isToolCall {
			continue
		}
		if block.id != "" {
			index := -1
			if count {
				index = len(calls)
			}
			records[block.id] = append(records[block.id], toolRecord{name: block.name, index: index})
		}
		if !count {
			continue
		}
		calls = append(calls, usage.ToolCall{
			SessionID: sessionID, RequestEntryID: r.ID, BlockIndex: i,
			ID: block.id, Name: block.name, CalledAt: at.UTC(),
			Skill: block.skill, MCPServer: mcpServer(block.name, nil),
		})
	}
	return calls
}

func (e *toolResultEntry) applyTo(call *usage.ToolCall) {
	call.Result = &usage.ToolResult{MarkedUnhelpful: e.Message.Useless.value}
	if e.Message.IsError.known {
		call.Result.IsError = new(e.Message.IsError.value)
	}
	if server := e.Message.Details.serverName; server != nil {
		call.MCPServer = mcpServer(call.Name, server)
	}
}

// request is the harness call in domain terms, with its purpose.
func (c harnessCall) request(sessionID string) usage.Request {
	request := toRequest(sessionID, c.ID, c.Provider, c.Model, c.Usage)
	// An empty purpose on a Request means it wasn't a harness call.
	request.Purpose = cmp.Or(c.Purpose, "(missing)")
	return request
}

// categoryOf classifies omp's purpose labels. Each compaction method has
// its own label, so new methods also count as maintenance.
func categoryOf(purpose string) usage.HarnessCallCategory {
	switch purpose {
	case "composer-prediction", "recap", "task-completion-probe", "title", "title-fork",
		"job-widget", "job-caption", "task-label", "auto-thinking":
		return usage.FeatureCategory
	case "web-search", "find":
		return usage.ToolCategory
	}
	if method, ok := strings.CutPrefix(purpose, "compaction:"); ok && method != "" {
		return usage.MaintenanceCategory
	}
	return usage.UnknownCategory
}

// compaction is the entry in domain terms: omp's tokens before and after.
func (c compactionEntry) compaction() usage.Compaction {
	return usage.Compaction{TokensBefore: c.TokensBefore, TokensAfter: c.TokensAfter}
}

// toRequest builds a Request from the fields assistant replies and harness
// calls share; they only differ in where those fields sit in the line.
func toRequest(sessionID, entryID, provider, model string, u entryUsage) usage.Request {
	return usage.Request{
		SessionID:       sessionID,
		EntryID:         entryID,
		Model:           provider + "/" + model,
		Input:           u.Input,
		Output:          u.Output,
		ReasoningTokens: u.ReasoningTokens.within(u.Output),
		CacheRead:       u.CacheRead,
		CacheWrite:      u.CacheWrite,
		Cost:            usage.NanoUSD(math.Round(u.Cost.Total * 1e9)),
	}
}

// contextSnapshot is how omp splits a request's prompt: nonMessageTokens is
// everything sent ahead of the messages, tool schemas included.
type contextSnapshot struct {
	NonMessageTokens int64
	ToolSchemaTokens int64
}

// composition is the snapshot in domain terms, or nil when there is none:
// the tool schemas are the tool definitions, and the rest of the non-message
// tokens are the instructions.
func (s *contextSnapshot) composition() *usage.Composition {
	if s == nil {
		return nil
	}
	return &usage.Composition{
		ToolDefinitions: s.ToolSchemaTokens,
		Instructions:    s.NonMessageTokens - s.ToolSchemaTokens,
	}
}

// A malformed optional count must not discard the rest of the request.
type reasoningCount struct {
	value int64
	known bool
}

func (c *reasoningCount) UnmarshalJSON(data []byte) error {
	n, err := strconv.ParseInt(string(data), 10, 64)
	*c = reasoningCount{value: n, known: err == nil && n >= 0}
	return nil
}

func (c reasoningCount) within(output int64) *int64 {
	if !c.known || c.value > output {
		return nil
	}
	return new(c.value)
}

// entryUsage is a request's tokens and cost, as omp writes them.
type entryUsage struct {
	Input           int64
	Output          int64
	ReasoningTokens reasoningCount
	CacheRead       int64
	CacheWrite      int64
	Cost            struct {
		Total float64 // USD, as omp priced the request
	}
}
