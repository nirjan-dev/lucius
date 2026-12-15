package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"math/big"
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
		Model        string      `json:"model"`
		Requests     int         `json:"requests"`
		Input        int64       `json:"input_tokens"`
		Output       int64       `json:"output_tokens"`
		CacheRead    int64       `json:"cache_read_tokens"`
		CacheWrite   int64       `json:"cache_write_tokens"`
		TotalTokens  int64       `json:"total_tokens"`
		Cost         json.Number `json:"cost_usd"`
		CacheHitRate int64       `json:"cache_hit_rate_bps"`
	} `json:"models"`
	Period struct {
		From *time.Time `json:"from"`
		To   *time.Time `json:"to"`
	} `json:"period"`
}

func (d Driver) Report() (usage.Report, error) {
	return d.report()
}

func (d Driver) ReportForTheLast(period time.Duration) (usage.Report, error) {
	since, err := sinceFlag(period)
	if err != nil {
		return usage.Report{}, err
	}
	return d.report("--since", since)
}

// sinceFlag writes period the way --since spells it: hours below two days
// (1h, 24h), whole days from two days up (2d, 7d). The CLI decides which
// periods it accepts.
func sinceFlag(period time.Duration) (string, error) {
	const day = 24 * time.Hour
	switch {
	case period >= 2*day && period%day == 0:
		return fmt.Sprintf("%dd", period/day), nil
	case period > 0 && period%time.Hour == 0:
		return fmt.Sprintf("%dh", period/time.Hour), nil
	}
	return "", fmt.Errorf("--since takes whole hours or days, not %s", period)
}

func (d Driver) report(flags ...string) (usage.Report, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	args := append([]string{"report", "--local", d.Dir, "--format", "json"}, flags...)
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, d.Binary, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return usage.Report{}, fmt.Errorf("lucius report: %w: %s", err, stderr.String())
	}

	var out reportJSON
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		return usage.Report{}, fmt.Errorf("decode lucius report: %w", err)
	}
	report := usage.Report{Period: usage.Period{From: out.Period.From, To: out.Period.To}}
	for _, m := range out.Models {
		cost, err := nanoUSD(m.Cost)
		if err != nil {
			return usage.Report{}, fmt.Errorf("decode lucius report: %s cost_usd: %w", m.Model, err)
		}
		report.Models = append(report.Models, usage.ModelTotals{
			Model:        m.Model,
			Requests:     m.Requests,
			Input:        m.Input,
			Output:       m.Output,
			CacheRead:    m.CacheRead,
			CacheWrite:   m.CacheWrite,
			TotalTokens:  m.TotalTokens,
			Cost:         cost,
			CacheHitRate: usage.BasisPoints(m.CacheHitRate),
		})
	}
	return report, nil
}

// nanoUSD reads a dollar amount such as 0.09965 exactly, without going
// through float64. A missing amount reads as zero, so the spec's diff shows it.
func nanoUSD(n json.Number) (usage.NanoUSD, error) {
	if n == "" {
		return 0, nil
	}
	r, ok := new(big.Rat).SetString(string(n))
	if !ok {
		return 0, fmt.Errorf("not a number: %q", n)
	}
	r.Mul(r, big.NewRat(1_000_000_000, 1))
	if !r.IsInt() || !r.Num().IsInt64() {
		return 0, fmt.Errorf("%q is not a whole number of nano-dollars", n)
	}
	return usage.NanoUSD(r.Num().Int64()), nil
}
