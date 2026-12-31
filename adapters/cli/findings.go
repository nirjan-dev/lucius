package cli

import (
	"cmp"
	"fmt"
	"io"
	"strings"

	"github.com/nirjan-dev/lucius/domain/usage"
)

// findingText is a finding in words: what the data shows, the numbers behind
// it, one change to try and what the data can't tell.
type findingText struct {
	claim    string
	evidence []string
	try      string
	limits   string
}

const costLimits = "Costs are API-equivalent, not your bill."

func describe(finding usage.Finding) findingText {
	switch f := finding.(type) {
	case usage.CostlyFeatures:
		return describeCostlyFeatures(f)
	case usage.LongConversations:
		return describeLongConversations(f)
	case usage.DominantSessions:
		return describeDominantSessions(f)
	case usage.HeavyOverhead:
		return findingText{
			claim: fmt.Sprintf("Tool definitions and instructions fill %s of your prompts.", percent(f.Share)),
			evidence: []string{
				fmt.Sprintf("Tool definitions: %s; instructions: %s", percent(f.ToolDefinitionsShare), percent(f.InstructionsShare)),
				fmt.Sprintf("Mean of %s tokens in each of %s", groupDigits(f.MeanTokensPerRequest), count(f.RequestsWithBreakdown, "request")),
			},
			try:    "Review which tools are enabled, and shorten instruction files.",
			limits: "Both parts are the harness's estimates, and Lucius can't size a single tool or file.",
		}
	case usage.FailedRequests:
		text := findingText{
			claim:  "Requests to these models often fail.",
			try:    "Check the model's access, limits and provider status.",
			limits: "Lucius doesn't know why a request failed.",
		}
		for _, m := range f.Models {
			text.evidence = append(text.evidence, fmt.Sprintf("%s: %s of %s failed (%s)",
				m.Model, groupDigits(int64(m.Failed)), count(m.Requests, "request"), percent(m.Share)))
		}
		return text
	}
	panic(fmt.Sprintf("cli: no wording for finding %T", finding))
}

func describeCostlyFeatures(f usage.CostlyFeatures) findingText {
	var total usage.BasisPoints
	var evidence, settings []string
	for i := range f.Features {
		feature := &f.Features[i]
		total += feature.Share
		evidence = append(evidence, fmt.Sprintf("%s: %s, %s, %s of cost",
			feature.Purpose, count(feature.Requests, "request"), cents(feature.Cost), percent(feature.Share)))
		if feature.Setting != "" {
			settings = append(settings, feature.Setting)
		}
	}
	try := "Turn off the ones you rarely use"
	if len(settings) > 0 {
		try += ": " + strings.Join(settings, ", ")
	}
	return findingText{
		claim:    fmt.Sprintf("Background features take %s of cost.", percent(total)),
		evidence: evidence,
		try:      try + ".",
		limits:   "Lucius can't see how useful a feature is to you. " + costLimits,
	}
}

func describeLongConversations(f usage.LongConversations) findingText {
	try := "Compact earlier"
	if f.Setting != "" {
		try += " with " + f.Setting
	}
	return findingText{
		claim: "Long conversations fill most of your context.",
		evidence: []string{
			fmt.Sprintf("%s of prompt tokens are in %s above 100k tokens", percent(f.Above100k.Share), count(f.Above100k.Requests, "request")),
			fmt.Sprintf("Messages are %s of prompts", percent(f.MessagesShare)),
			fmt.Sprintf("%s of %s went above 100k; %s", groupDigits(int64(f.SessionsAbove100k)), count(f.Sessions, "session"), count(f.Compactions, "compaction")),
		},
		try:    try + ", then compare the next period.",
		limits: "This shows size, not worse results. Compacting loses detail, and cached tokens are cheap, so it may save little.",
	}
}

func describeDominantSessions(f usage.DominantSessions) findingText {
	text := findingText{
		claim:  "One session takes a large share of cost.",
		try:    "Give each task its own session.",
		limits: "One long task can be a good reason for a long session. Subagent costs are left out. " + costLimits,
	}
	if n := len(f.Sessions); n > 1 {
		text.claim = fmt.Sprintf("%d sessions each take a large share of cost.", n)
	}
	for i := range f.Sessions {
		s := &f.Sessions[i]
		text.evidence = append(text.evidence, fmt.Sprintf("%s (%s, %s): %s, %s, %s of cost",
			extendSuffix(s.Session.ID, "", 8), s.Session.Kind, cmp.Or(s.Session.Project, "unknown project"),
			count(s.Requests, "request"), cents(s.Cost), percent(s.Share)))
	}
	return text
}

func gapText(gap usage.EvidenceGap) string {
	switch gap.Reason {
	case usage.TooFewSessions:
		return fmt.Sprintf("needs at least %d sessions", gap.Needs)
	case usage.TooFewRequests:
		return fmt.Sprintf("needs a model with at least %d requests", gap.Needs)
	case usage.TooFewCompositions:
		return fmt.Sprintf("needs a context breakdown for at least %d%% of prompt tokens", gap.Needs)
	case usage.NoCost:
		return "no request has a cost"
	}
	return string(gap.Reason)
}

func kindLabel(kind usage.FindingKind) string {
	switch kind {
	case usage.CostlyFeaturesKind:
		return "Costly background features"
	case usage.LongConversationsKind:
		return "Long conversations"
	case usage.DominantSessionsKind:
		return "One session dominates"
	case usage.HeavyOverheadKind:
		return "Heavy fixed overhead"
	case usage.FailedRequestsKind:
		return "Many failed requests"
	}
	return string(kind)
}

func writeFindings(w io.Writer, r usage.Report) error {
	_, err := fmt.Fprintf(w, "Period: %s\n\n%s\n", periodText(r.Period), findingsText(r.Findings))
	return err
}

// findingsText keeps "nothing found" apart from "not enough evidence".
func findingsText(f usage.Findings) string {
	var b strings.Builder
	b.WriteString("FINDINGS")
	switch {
	case len(f.Found) > 0:
	case len(f.Unjudged) > 0:
		b.WriteString("\nNo findings, but the checks below lacked the evidence to judge.")
	default:
		b.WriteString("\nNothing found.")
	}
	for i, finding := range f.Found {
		if i > 0 {
			b.WriteString("\n")
		}
		text := describe(finding)
		b.WriteString("\n" + text.claim)
		for _, line := range text.evidence {
			b.WriteString("\n  - " + line)
		}
		b.WriteString("\n  Try: " + text.try + "\n  Limits: " + text.limits)
	}
	if len(f.Unjudged) > 0 {
		b.WriteString("\n\nNOT ENOUGH EVIDENCE")
		for _, u := range f.Unjudged {
			b.WriteString("\n  - " + kindLabel(u.Kind) + ": " + gapText(u.Gap))
		}
	}
	return b.String()
}

// count writes a number with its noun: "1 request", "1,234 requests".
func count(n int, noun string) string {
	if n != 1 {
		noun += "s"
	}
	return groupDigits(int64(n)) + " " + noun
}

// cents rounds a cost half up to whole cents, unlike the report's exact costs.
func cents(n usage.NanoUSD) string {
	const cent = 10_000_000
	if n > 0 && n < cent {
		return "under $0.01"
	}
	rounded := (int64(n) + cent/2) / cent
	return fmt.Sprintf("$%s.%02d", groupDigits(rounded/100), rounded%100)
}
