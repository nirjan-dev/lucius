// Package cli is the lucius command line, and the driver that runs it from
// acceptance tests.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
)

// HelpText is the top-level usage message, printed by `lucius help` and after
// a command-line error.
const HelpText = `Usage: lucius <command>

Commands:
  report    print the usage report (--local <sessions dir> [--format json])
  version   print the version
  help      show this help
`

// Run executes the lucius command line. version is what `lucius version`
// prints; main sets it at build time.
func Run(args []string, stdout io.Writer, version string) error {
	if len(args) == 0 {
		_, err := io.WriteString(stdout, HelpText)
		return err
	}

	switch args[0] {
	case "report":
		return handleReportCommand(args, stdout)
	case "version":
		_, err := fmt.Fprintln(stdout, version)
		return err
	case "help", "-h", "--help":
		_, err := io.WriteString(stdout, HelpText)
		return err
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func handleReportCommand(args []string, stdout io.Writer) error {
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

	_, err := io.WriteString(stdout, `{"usage":[]}`)
	return err
}
