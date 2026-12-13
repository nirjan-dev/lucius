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
	"slices"

	"github.com/nirjan-dev/lucius/domain/usage"
)

func Report(sessions fs.FS) (usage.Report, error) {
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

		var request sessionLineObject
		if err := json.Unmarshal(readLine, &request); err != nil {
			continue
		}

		if request.Type == "session" {
			seenHeader = true
			continue
		}

		if !seenHeader {
			continue
		}

		if !slices.Contains([]string{"model_usage", "message"}, request.Type) {
			continue
		}

		if request.Message.Role == "assistant" {
			requests = append(requests, usage.Request{
				Model:      request.Message.Provider + "/" + request.Message.Model,
				Input:      request.Message.Usage.Input,
				Output:     request.Message.Usage.Output,
				CacheRead:  request.Message.Usage.CacheRead,
				CacheWrite: request.Message.Usage.CacheWrite,
				Cost:       usage.NanoUSD(math.Round(request.Message.Usage.Cost.Total * 1e9)),
			})
		} else if request.Usage.Cost.Total > 0 {
			requests = append(requests, usage.Request{
				Model:      request.Provider + "/" + request.Model,
				Input:      request.Usage.Input,
				Output:     request.Usage.Output,
				CacheRead:  request.Usage.CacheRead,
				CacheWrite: request.Usage.CacheWrite,
				Cost:       usage.NanoUSD(math.Round(request.Usage.Cost.Total * 1e9)),
			})
		}

	}

	return requests, nil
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

type sessionLineObject struct {
	Type    string
	Message struct {
		Role     string
		Model    string
		Provider string
		Usage    sessionLineUsage
	}
	Completion struct {
		Reply string
	}
	Usage    sessionLineUsage
	Provider string
	Model    string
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
