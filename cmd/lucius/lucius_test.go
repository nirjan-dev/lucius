package main_test

import (
	"io/fs"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/nirjan-dev/lucius/adapters/cli"
	"github.com/nirjan-dev/lucius/domain/harness/omp/omptest"
	"github.com/nirjan-dev/lucius/specifications"
)

func TestAcceptanceReportCLI(t *testing.T) {
	bin := buildCLI(t)
	specifications.ReportSpecification(t, justRecorded{cli.Driver{Binary: bin, Dir: t.TempDir()}})
}

func TestAcceptanceFindingsCLI(t *testing.T) {
	bin := buildCLI(t)
	specifications.FindingsSpecification(t, func(t *testing.T) specifications.Lucius {
		return justRecorded{cli.Driver{Binary: bin, Dir: t.TempDir()}}
	})
}

// justRecorded keeps the promise Lucius.Ship makes: before shipping, it moves
// every time in the sessions so that the newest request finished just now.
type justRecorded struct {
	specifications.Lucius
}

func (j justRecorded) Ship(sessions fs.FS) error {
	shifted, err := omptest.ShiftedSessions(sessions, time.Now())
	if err != nil {
		return err
	}
	return j.Lucius.Ship(shifted)
}

func buildCLI(t *testing.T) string {
	bin := filepath.Join(t.TempDir(), "lucius")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	return bin
}
