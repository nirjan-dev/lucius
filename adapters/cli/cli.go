// Package cli is the lucius command line, and the driver that runs it from
// acceptance tests.
package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/nirjan-dev/lucius/domain/usage"
)

type App struct {
	Out         io.Writer
	Version     string
	BuildReport func(sessions fs.FS) (usage.Report, error)
}

// reportOutput is what `lucius report --format json` prints: the CLI's output
// contract, separate from the domain's types.
type reportOutput struct {
	Models []modelOutput `json:"models"`
}

type modelOutput struct {
	Model        string      `json:"model"`
	Requests     int         `json:"requests"`
	Input        int64       `json:"input_tokens"`
	Output       int64       `json:"output_tokens"`
	CacheRead    int64       `json:"cache_read_tokens"`
	CacheWrite   int64       `json:"cache_write_tokens"`
	TotalTokens  int64       `json:"total_tokens"`
	Cost         json.Number `json:"cost_usd"`
	CacheHitRate int64       `json:"cache_hit_rate_bps"`
}

func newReportOutput(r usage.Report) reportOutput {
	out := reportOutput{Models: []modelOutput{}} // [] rather than null when empty
	for _, m := range r.Models {
		out.Models = append(out.Models, modelOutput{
			Model:        m.Model,
			Requests:     m.Requests,
			Input:        m.Input,
			Output:       m.Output,
			CacheRead:    m.CacheRead,
			CacheWrite:   m.CacheWrite,
			TotalTokens:  m.TotalTokens,
			Cost:         json.Number(dollars(m.Cost)),
			CacheHitRate: int64(m.CacheHitRate),
		})
	}
	return out
}

// dollars writes an amount exactly, without float64: 99650000 nano-dollars is
// "0.09965", and whole amounts have no decimal point.
func dollars(n usage.NanoUSD) string {
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	const nano = 1_000_000_000
	s := fmt.Sprintf("%s%d.%09d", sign, n/nano, n%nano)
	return strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
}

// HelpText is the top-level usage message, printed by `lucius help` and after
// a command-line error.
const HelpText = `Usage: lucius <command>

Commands:
  report    print the usage report (--local <sessions dir> [--format json])
  version   print the version
  help      show this help
`

func (a *App) Run(args []string) error {
	if len(args) == 0 {
		_, err := io.WriteString(a.Out, HelpText)
		return err
	}

	switch args[0] {
	case "report":
		return a.handleReportCommand(args)
	case "version":
		_, err := fmt.Fprintln(a.Out, a.Version)
		return err
	case "help", "-h", "--help":
		_, err := io.WriteString(a.Out, HelpText)
		return err
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func (a *App) handleReportCommand(args []string) error {
	flags := flag.NewFlagSet("report", flag.ContinueOnError)
	flags.SetOutput(io.Discard)

	local := flags.String("local", "", "sessions directory to report on")
	format := flags.String("format", "json", "output format: json")

	if err := flags.Parse(args[1:]); err != nil {
		return fmt.Errorf("report: %w", err)
	}

	if *local == "" {
		return errors.New("report: --local is required")
	}
	if *format != "json" {
		return fmt.Errorf("report: unsupported format %q", *format)
	}

	if flags.NArg() > 0 {
		return fmt.Errorf("report: unexpected arguments %q", flags.Args())
	}

	sessions := os.DirFS(*local)
	output, err := a.BuildReport(sessions)
	if err != nil {
		return err
	}
	return json.NewEncoder(a.Out).Encode(newReportOutput(output))
}
