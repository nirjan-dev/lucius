// Command lucius reads coding-agent sessions and recommends configuration
// changes backed by evidence.
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/nirjan-dev/lucius/adapters/cli"
	"github.com/nirjan-dev/lucius/domain/harness/omp"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	app := cli.App{Out: os.Stdout, Version: version, BuildReport: omp.Report, Now: time.Now}
	if err := app.Run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "lucius: %v\n\n%s", err, cli.HelpText)
		os.Exit(2)
	}
}
