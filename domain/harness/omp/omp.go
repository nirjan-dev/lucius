package omp

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"time"

	"github.com/nirjan-dev/lucius/domain/usage"
)

// Report reads every omp session file under sessions and builds the report
// from the requests, tool calls and compactions in period.
func Report(sessions fs.FS, period usage.Period) (usage.Report, error) {
	entries, err := ReadSessions(sessions, period)
	if err != nil {
		return usage.Report{}, err
	}
	rows, err := usage.SessionsOf(entries.Sessions, entries.Requests)
	if err != nil {
		return usage.Report{}, err
	}
	report := usage.Report{
		Models:            usage.Totals(entries.Requests),
		Period:            period,
		Context:           usage.ContextOf(entries.Requests, entries.Compactions),
		HarnessCalls:      usage.HarnessCallsOf(entries.Requests, categoryOf),
		Tools:             usage.ToolsOf(entries.ToolCalls),
		RequestEndReasons: usage.RequestEndReasonsOf(entries.Requests),
		Reasoning:         usage.ReasoningOf(entries.Requests),
		SessionGroups:     usage.SessionGroupsOf(rows, entries.Requests),
		Sessions:          rows,
	}
	report.Findings = usage.FindingsOf(&report, settings)
	return report, nil
}

// Entries holds session metadata and the requests, tool calls and compactions
// recorded during the report period.
type Entries struct {
	Sessions    []usage.Session
	Requests    []usage.Request
	ToolCalls   []usage.ToolCall
	Compactions []usage.Compaction
}

// ReadSessions reads the omp files under sessions. The period filters requests
// (including their tool calls) and compactions by entry time, not sessions
// by start time. Byte-identical files count once. Any other repeated session
// ID is an error. Entries a fork copied count once, in the session that
// started first.
func ReadSessions(sessions fs.FS, period usage.Period) (Entries, error) {
	files, err := findSessionFiles(sessions)
	if err != nil {
		return Entries{}, err
	}
	if err := sortByStart(sessions, files); err != nil {
		return Entries{}, err
	}

	var entries Entries
	sources := sessionSources{
		byID:   make(map[string]sessionSource),
		copies: make(map[string]string),
	}
	counted := make(countedEntries)
	for _, file := range files {
		if err := entries.readSessionFile(sessions, file, period, sources, counted); err != nil {
			return Entries{}, err
		}
	}
	resolveParents(entries.Sessions, sources)
	return entries, nil
}

// countedEntries are the entries already counted, in any session.
type countedEntries map[entryKey]struct{}

// add reports whether the entry is new, and remembers it. Without an ID, a
// copy can't be told from another entry, so it always counts.
func (counted countedEntries) add(key entryKey) bool {
	if key.id == "" {
		return true
	}
	if _, seen := counted[key]; seen {
		return false
	}
	counted[key] = struct{}{}
	return true
}

// sortByStart puts the session that started first ahead of its forks. Files
// that started together keep their order.
func sortByStart(sessions fs.FS, files []string) error {
	starts := make(map[string]time.Time, len(files))
	for _, file := range files {
		start, err := startOf(sessions, file)
		if err != nil {
			return err
		}
		starts[file] = start
	}
	slices.SortStableFunc(files, func(a, b string) int { return starts[a].Compare(starts[b]) })
	return nil
}

// startOf is the time of the file's first session header, or zero if it has
// none.
func startOf(sessions fs.FS, file string) (start time.Time, err error) {
	openedFile, err := sessions.Open(file)
	if err != nil {
		return time.Time{}, err
	}
	defer func() { err = errors.Join(err, openedFile.Close()) }()

	reader := bufio.NewReader(openedFile)
	for {
		line, err := reader.ReadBytes('\n')
		if errors.Is(err, io.EOF) {
			return time.Time{}, nil
		}
		if err != nil {
			return time.Time{}, fmt.Errorf("omp: read %s: %w", file, err)
		}
		entry, key, ok := decodeEntry(line)
		if !ok {
			continue
		}
		if header, isHeader := entry.(sessionHeader); isHeader && header.ID != "" {
			return key.at, nil
		}
	}
}

func (entries *Entries) readSessionFile(sessions fs.FS, file string, period usage.Period, sources sessionSources, counted countedEntries) (err error) {
	openedFile, err := sessions.Open(file)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, openedFile.Close()) }()

	reader := bufio.NewReader(openedFile)
	var session *usage.Session
	var legacyParent bool
	var next assistantPosition
	var effort usage.Effort
	records := make(toolRecords)
	for {
		readLine, err := reader.ReadBytes('\n')
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("omp: read %s: %w", file, err)
		}

		entry, key, ok := decodeEntry(readLine)
		if !ok {
			continue
		}
		at := key.at

		// A session's identity can be recorded long before its first request
		// in the period.
		count := session != nil && isWithinPeriod(at, period)
		switch e := entry.(type) {
		case sessionHeader:
			records.match(entries.ToolCalls)
			clear(records)
			session = nil
			if e.ID == "" {
				continue
			}
			if previous, seen := sources.byID[e.ID]; seen {
				// An exact copy must collide at its first valid header,
				// before it can add any requests or compactions.
				return sources.checkCopy(sessions, file, previous.file, e.ID)
			}
			sources.byID[e.ID] = sessionSource{file: file, parent: e.ParentSession}
			entries.Sessions = append(entries.Sessions, e.session(at))
			session = &entries.Sessions[len(entries.Sessions)-1]
			legacyParent = e.legacyParent()
			next = assistantPosition{firstInSession: true}
			effort = ""
		case thinkingLevelChange:
			effort = e.effort()
		case sessionInit:
			if session != nil {
				e.applyTo(session, legacyParent)
			}
		case userPrompt:
			next.firstAfterUserPrompt = true
		case assistantReply:
			count = count && counted.add(key)
			if count {
				entries.Requests = append(entries.Requests, e.request(session.ID, next, effort))
			}
			if session != nil {
				entries.ToolCalls = e.appendToolCalls(entries.ToolCalls, session.ID, at, records, count)
			}
			// Even an excluded or copied reply consumes the first reply of a
			// session or prompt.
			next = assistantPosition{afterContextBreak: !count}
		case toolResultEntry:
			if id := e.Message.ToolCallID; session != nil && id != "" {
				records[id] = append(records[id], toolRecord{name: e.Message.ToolName, result: &e})
			}
		case harnessCall:
			if count && counted.add(key) {
				entries.Requests = append(entries.Requests, e.request(session.ID))
			}
		case compactionEntry:
			// File order determines adjacency, even when the period excludes the entry.
			next.afterContextBreak = true
			if count && counted.add(key) {
				entries.Compactions = append(entries.Compactions, e.compaction())
			}
		}
	}

	records.match(entries.ToolCalls)
	return nil
}

func (sources sessionSources) checkCopy(sessions fs.FS, file, original, id string) error {
	if file != original {
		same, err := identicalFiles(sessions, original, file)
		if err != nil {
			return fmt.Errorf("omp: compare session files for %q: %w", id, err)
		}
		if same {
			sources.copies[file] = original
			return nil
		}
	}
	return fmt.Errorf("omp: duplicate session ID %q", id)
}

// Reopen both files only on a collision. The header can follow other records,
// and even an unfinished last line must match. ReadSlice bounds memory for
// large tool results by returning fragments when the buffer fills.
func identicalFiles(fsys fs.FS, first, second string) (same bool, err error) {
	a, err := fsys.Open(first)
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, a.Close()) }()
	b, err := fsys.Open(second)
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, b.Close()) }()

	left, right := bufio.NewReader(a), bufio.NewReader(b)
	for {
		x, leftDone, err := readFragment(left)
		if err != nil {
			return false, err
		}
		y, rightDone, err := readFragment(right)
		if err != nil {
			return false, err
		}
		if leftDone != rightDone || !bytes.Equal(x, y) {
			return false, nil
		}
		if leftDone {
			return true, nil
		}
	}
}

func readFragment(r *bufio.Reader) (data []byte, done bool, err error) {
	data, err = r.ReadSlice('\n')
	switch {
	case errors.Is(err, io.EOF):
		return data, true, nil
	case errors.Is(err, bufio.ErrBufferFull):
		return data, false, nil
	default:
		return data, false, err
	}
}

// isWithinPeriod reports whether timestamp falls in period: at or after From,
// and before To. A nil end is open.
func isWithinPeriod(timestamp time.Time, period usage.Period) bool {
	if period.From != nil && timestamp.Before(*period.From) {
		return false
	}

	if period.To != nil && !timestamp.Before(*period.To) {
		return false
	}

	return true
}

func findSessionFiles(dir fs.FS) ([]string, error) {
	var files []string

	err := fs.WalkDir(dir, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if path.Ext(d.Name()) != ".jsonl" {
			return nil
		}
		files = append(files, p)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, err
}
