package omp

import (
	"bufio"
	"encoding/json"
	"io"
	"io/fs"
	"log"
	"path"

	"github.com/nirjan-dev/lucius/domain/usage"
)

func Report(sessions fs.FS) (usage.Report, error) {
	report := usage.Report{
		Models: []usage.ModelTotals{{}},
	}

	sessionFiles, err := findSessionFiles(sessions)
	if err != nil {
		return report, err
	}

	// for each file, parse the lines and calculate the values
	for _, file := range sessionFiles {
		modelTotals, err := calculateModelTotalsFromFile(sessions, file)
		if err != nil {
			return report, err
		}
		report.Models[0] = modelTotals
	}

	return report, nil
}

func calculateModelTotalsFromFile(sessions fs.FS, file string) (usage.ModelTotals, error) {
	modelTotals := usage.ModelTotals{}
	openedFile, err := sessions.Open(file)
	if err != nil {
		return modelTotals, err
	}
	defer func() {
		err := openedFile.Close()
		if err != nil {
			log.Fatalf("error closing session file %v", err)
		}
	}()

	reader := bufio.NewReader(openedFile)
	for {
		readLine, err := reader.ReadBytes('\n')
		if err == io.EOF {
			break
		}
		if err != nil {
			break
		}

		var request requestObject
		err = json.Unmarshal(readLine, &request)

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

		return modelTotals, nil
	}

	return modelTotals, nil
}

func findSessionFiles(dir fs.FS) ([]string, error) {
	var files []string

	err := fs.WalkDir(dir, ".", func(filepath string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if path.Ext(d.Name()) != ".jsonl" {
			return nil
		}
		files = append(files, filepath)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, err
}

type requestObject struct {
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
