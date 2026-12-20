package omp

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"time"

	"github.com/nirjan-dev/lucius/domain/usage"
)

// Report reads every omp session file under sessions and builds the report
// from the requests and compactions in period.
func Report(sessions fs.FS, period usage.Period) (usage.Report, error) {
	entries, err := ReadSessions(sessions, period)
	if err != nil {
		return usage.Report{}, err
	}
	rows, err := usage.SessionsOf(entries.Sessions, entries.Requests)
	if err != nil {
		return usage.Report{}, err
	}
	return usage.Report{
		Models:        usage.Totals(entries.Requests),
		Period:        period,
		Context:       usage.ContextOf(entries.Requests, entries.Compactions),
		HarnessCalls:  usage.HarnessCallsOf(entries.Requests, categoryOf),
		SessionGroups: usage.SessionGroupsOf(rows, entries.Requests),
		Sessions:      rows,
	}, nil
}

// Entries holds session metadata and the requests and compactions recorded
// during the report period.
type Entries struct {
	Sessions    []usage.Session
	Requests    []usage.Request
	Compactions []usage.Compaction
}

// ReadSessions reads the omp files under sessions. The period filters requests
// and compactions by entry time, not sessions by start time. Session IDs must
// be unique so each request belongs to exactly one session.
func ReadSessions(sessions fs.FS, period usage.Period) (Entries, error) {
	files, err := findSessionFiles(sessions)
	if err != nil {
		return Entries{}, err
	}

	var entries Entries
	sources := make(map[string]sessionSource)
	for _, file := range files {
		if err := entries.readSessionFile(sessions, file, period, sources); err != nil {
			return Entries{}, err
		}
	}
	resolveParents(entries.Sessions, sources)
	return entries, nil
}

func (entries *Entries) readSessionFile(sessions fs.FS, file string, period usage.Period, sources map[string]sessionSource) (err error) {
	openedFile, err := sessions.Open(file)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, openedFile.Close()) }()

	reader := bufio.NewReader(openedFile)
	var session *usage.Session
	var legacyParent bool
	var next assistantPosition
	for {
		readLine, err := reader.ReadBytes('\n')
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("omp: read %s: %w", file, err)
		}

		entry, at, ok := decodeEntry(readLine)
		if !ok {
			continue
		}

		// Only requests and compactions are filtered by period. A session's
		// identity can be recorded long before its first request in the period.
		count := session != nil && isWithinPeriod(at, period)
		switch e := entry.(type) {
		case sessionHeader:
			session = nil
			if e.ID == "" {
				continue
			}
			if _, seen := sources[e.ID]; seen {
				return fmt.Errorf("omp: duplicate session ID %q", e.ID)
			}
			sources[e.ID] = sessionSource{file: file, parent: e.ParentSession}
			entries.Sessions = append(entries.Sessions, e.session(at))
			session = &entries.Sessions[len(entries.Sessions)-1]
			legacyParent = e.legacyParent()
			next = assistantPosition{firstInSession: true}
		case sessionInit:
			if session != nil {
				e.applyTo(session, legacyParent)
			}
		case userPrompt:
			next.firstAfterUserPrompt = true
		case assistantReply:
			if count {
				entries.Requests = append(entries.Requests, e.request(session.ID, next))
			}
			// Even an excluded reply consumes the first reply of a session or prompt.
			next = assistantPosition{afterContextBreak: !count}
		case harnessCall:
			if count {
				entries.Requests = append(entries.Requests, e.request(session.ID))
			}
		case compactionEntry:
			// File order determines adjacency, even when the period excludes the entry.
			next.afterContextBreak = true
			if count {
				entries.Compactions = append(entries.Compactions, e.compaction())
			}
		}
	}

	return nil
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
