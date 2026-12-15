package omp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"path"

	"github.com/nirjan-dev/lucius/domain/usage"
)

// Report reads every omp session file under sessions and totals their
// requests per model.
func Report(sessions fs.FS, period usage.Period) (usage.Report, error) {
	sessionFiles, err := findSessionFiles(sessions)
	if err != nil {
		return usage.Report{}, err
	}

	var requests []usage.Request
	for _, file := range sessionFiles {
		fileRequests, err := requestsFromFile(sessions, file)
		if err != nil {
			return usage.Report{}, err
		}
		requests = append(requests, fileRequests...)
	}

	return usage.Report{Models: usage.Totals(requests)}, nil
}

// requestsFromFile returns the requests in one session file: assistant
// messages and helper calls that come after the session header.
func requestsFromFile(sessions fs.FS, file string) (requests []usage.Request, err error) {
	openedFile, err := sessions.Open(file)
	if err != nil {
		return nil, err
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
			return nil, fmt.Errorf("omp: read %s: %w", file, err)
		}

		var line sessionLine
		if err := json.Unmarshal(readLine, &line); err != nil {
			continue
		}

		switch line.Type {
		case "session":
			seenHeader = true
		case "message":
			if seenHeader && line.Message.Role == "assistant" {
				requests = append(requests, toRequest(line.Message.Provider, line.Message.Model, line.Message.Usage))
			}
		case "model_usage":
			if seenHeader {
				requests = append(requests, toRequest(line.Provider, line.Model, line.Usage))
			}
		}
	}

	return requests, nil
}

// toRequest builds a Request from the fields assistant messages and helper
// calls share; they only differ in where those fields sit in the line.
func toRequest(provider, model string, u sessionLineUsage) usage.Request {
	return usage.Request{
		Model:      provider + "/" + model,
		Input:      u.Input,
		Output:     u.Output,
		CacheRead:  u.CacheRead,
		CacheWrite: u.CacheWrite,
		Cost:       usage.NanoUSD(math.Round(u.Cost.Total * 1e9)),
	}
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

// sessionLine is one line of an omp session file, cut down to the fields
// Lucius reads. It has no field that can hold text, so prompts, replies and
// tool output are never decoded.
type sessionLine struct {
	Type    string
	Message struct { // assistant messages
		Role     string
		Model    string
		Provider string
		Usage    sessionLineUsage
	}
	Provider string // helper calls (model_usage)
	Model    string
	Usage    sessionLineUsage
}

type sessionLineUsage struct {
	Input      int64
	Output     int64
	CacheRead  int64
	CacheWrite int64
	Cost       struct {
		Total float64 // USD, as omp priced the request
	}
}
