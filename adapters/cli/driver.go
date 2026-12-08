package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"time"

	"github.com/nirjan-dev/lucius/domain/usage"
)

// Driver runs the lucius binary at Binary. Ship copies sessions into Dir.
type Driver struct {
	Binary string
	Dir    string
}

func (d Driver) Ship(sessions fs.FS) error {
	return os.CopyFS(d.Dir, sessions)
}

// reportJSON is what `lucius report --format json` prints: the CLI's output
// contract, kept apart from the specification's types.
type reportJSON struct {
	Models []struct {
		Model      string `json:"model"`
		Requests   int    `json:"requests"`
		Input      int64  `json:"input_tokens"`
		Output     int64  `json:"output_tokens"`
		CacheRead  int64  `json:"cache_read_tokens"`
		CacheWrite int64  `json:"cache_write_tokens"`
	} `json:"models"`
}

func (d Driver) Report() (usage.Report, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, d.Binary, "report", "--local", d.Dir, "--format", "json")
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return usage.Report{}, fmt.Errorf("lucius report: %w: %s", err, stderr.String())
	}

	var out reportJSON
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		return usage.Report{}, fmt.Errorf("decode lucius report: %w", err)
	}
	var report usage.Report
	for _, m := range out.Models {
		report.Models = append(report.Models, usage.ModelTotals{
			Model:      m.Model,
			Requests:   m.Requests,
			Input:      m.Input,
			Output:     m.Output,
			CacheRead:  m.CacheRead,
			CacheWrite: m.CacheWrite,
		})
	}
	return report, nil
}
