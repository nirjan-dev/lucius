// Command lucius reads coding-agent sessions and recommends configuration
// changes backed by evidence.
package main

import (
	"fmt"
	"os"

	"github.com/nirjan-dev/lucius/adapters/cli"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	if err := cli.Run(os.Args[1:], os.Stdout, version); err != nil {
		fmt.Fprintf(os.Stderr, "lucius: %v\n\n%s", err, cli.HelpText)
		os.Exit(2)
	}
}
