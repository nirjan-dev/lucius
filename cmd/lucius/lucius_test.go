package main_test

import (
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/nirjan-dev/lucius/adapters/cli"
	"github.com/nirjan-dev/lucius/specifications"
)

func TestAcceptanceReportCLI(t *testing.T) {
	bin := buildCLI(t)
	specifications.ReportSpecification(t, cli.Driver{Binary: bin, Dir: t.TempDir()})
}

func buildCLI(t *testing.T) string {
	bin := filepath.Join(t.TempDir(), "lucius")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	return bin
}
