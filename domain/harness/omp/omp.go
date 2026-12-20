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
	sessionFiles, err := findSessionFiles(sessions)
	if err != nil {
		return usage.Report{}, err
	}

	var requests []usage.Request
	var compactions []usage.Compaction
	for _, file := range sessionFiles {
		fileRequests, fileCompactions, err := readSessionFile(sessions, file, period)
		if err != nil {
			return usage.Report{}, err
		}
		requests = append(requests, fileRequests...)
		compactions = append(compactions, fileCompactions...)
	}

	return usage.Report{
		Models:       usage.Totals(requests),
		Period:       period,
		Context:      usage.ContextOf(requests, compactions),
		HarnessCalls: usage.HarnessCallsOf(requests, categoryOf),
	}, nil
}

// readSessionFile returns what one session file recorded in period after its
// session header: its requests (assistant messages and harness calls) and its
// compactions.
func readSessionFile(sessions fs.FS, file string, period usage.Period) (requests []usage.Request, compactions []usage.Compaction, err error) {
	openedFile, err := sessions.Open(file)
	if err != nil {
		return nil, nil, err
	}
	defer func() { err = errors.Join(err, openedFile.Close()) }()

	reader := bufio.NewReader(openedFile)
	var seenHeader bool
	for {
		readLine, err := reader.ReadBytes('\n')
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, fmt.Errorf("omp: read %s: %w", file, err)
		}

		entry, at, ok := decodeEntry(readLine)
		if !ok {
			continue
		}
		if _, isHeader := entry.(sessionHeader); isHeader {
			seenHeader = true
			continue
		}
		// Nothing counts before the session header or outside the period.
		if !seenHeader || !isWithinPeriod(at, period) {
			continue
		}

		switch e := entry.(type) {
		case sessionHeader: // read above
		case assistantReply:
			requests = append(requests, e.request())
		case harnessCall:
			requests = append(requests, e.request())
		case compactionEntry:
			compactions = append(compactions, e.compaction())
		}
	}

	return requests, compactions, nil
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
