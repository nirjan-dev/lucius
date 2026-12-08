// Package cli drives a built lucius binary, the way a user would.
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

	"github.com/nirjan-dev/lucius/specifications"
)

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
	Usage []struct {
		Model      string `json:"model"`
		Requests   int    `json:"requests"`
		Input      int64  `json:"input_tokens"`
		Output     int64  `json:"output_tokens"`
		CacheRead  int64  `json:"cache_read_tokens"`
		CacheWrite int64  `json:"cache_write_tokens"`
	} `json:"usage"`
}

func (d Driver) Report() (specifications.Report, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, d.Binary, "report", "--local", d.Dir, "--format", "json")
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return specifications.Report{}, fmt.Errorf("lucius report: %w: %s", err, stderr.String())
	}

	var out reportJSON
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		return specifications.Report{}, fmt.Errorf("decode lucius report: %w", err)
	}
	var report specifications.Report
	for _, u := range out.Usage {
		report.Models = append(report.Models, specifications.ModelUsage{
			Model:      u.Model,
			Requests:   u.Requests,
			Input:      u.Input,
			Output:     u.Output,
			CacheRead:  u.CacheRead,
			CacheWrite: u.CacheWrite,
		})
	}
	return report, nil
}
