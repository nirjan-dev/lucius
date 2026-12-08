package omp

import (
	"bufio"
	"encoding/json"
	"errors"
	"io/fs"
	"strings"

	"github.com/nirjan-dev/lucius/domain/usage"
)

func Report(sessions fs.FS) (usage.Report, error) {
	report := usage.Report{
		Models: []usage.ModelTotals{{}},
	}

	requestFiles, err := findJSONLFiles(sessions)
	if err != nil {
		return report, err
	}

	type RequestObject struct {
		Type    string
		Message struct {
			Role     string
			Model    string
			Provider string
			Usage    struct {
				Input      int64
				Output     int64
				CacheRead  int64
				CacheWrite int64
			}
		}
	}

	// for each file, parse the lines and calculate the values
	for _, file := range requestFiles {
		openedFile, err := sessions.Open(file)
		if err != nil {
			return report, err
		}
		defer openedFile.Close()

		scanner := bufio.NewScanner(openedFile)
		for scanner.Scan() {
			if errors.Is(scanner.Err(), errors.New("EOF")) {
				break
			}

			var request RequestObject
			err := json.Unmarshal(scanner.Bytes(), &request)

			if err != nil {

				continue
			}
			if request.Type != "message" || request.Message.Role != "assistant" {
				continue
			}

			modelTotals := usage.ModelTotals{
				Model:      request.Message.Provider + "/" + request.Message.Model,
				Requests:   1,
				Input:      request.Message.Usage.Input,
				Output:     request.Message.Usage.Output,
				CacheRead:  request.Message.Usage.CacheRead,
				CacheWrite: request.Message.Usage.CacheWrite,
			}

			report.Models[0] = modelTotals
			break
		}
	}

	return report, nil
}

func findJSONLFiles(dir fs.FS) ([]string, error) {
	var files []string

	err := fs.WalkDir(dir, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if strings.Split(d.Name(), ".")[1] != "jsonl" {
			return nil
		}
		files = append(files, path)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, err
}
