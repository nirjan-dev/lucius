package cli_test

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/adapters/cli"
	"github.com/nirjan-dev/lucius/domain/usage"
)

func TestReport(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name    string
		args    []string
		wantErr bool
		wantOut string
	}{
		{"json report", []string{"report", "--local", dir, "--format", "json"}, false, `{"models":[]}` + "\n"},
		{"--local=dir form, default format", []string{"report", "-local=" + dir}, false, `{"models":[]}` + "\n"},
		{"missing --local", []string{"report"}, true, ""},
		{"format without a value", []string{"report", "--local", dir, "--format"}, true, ""},
		{"unknown flag", []string{"report", "--local", dir, "--nope"}, true, ""},
		{"--local without a value", []string{"report", "--local", "--format", "json"}, true, ""},
		{"extra argument", []string{"report", "--local", dir, "--format", "json", "extra"}, true, ""},
		{"extra argument before a flag", []string{"report", "--local", dir, "extra", "--format", "json"}, true, ""},
		{"unsupported format", []string{"report", "--local", dir, "--format", "xml"}, true, ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {

			var out bytes.Buffer
			stub := &StubReportBuilder{}
			app := cli.App{BuildReport: stub.BuildReport}
			app.Out = &out

			err := app.Run(tc.args)
			if tc.wantErr {
				assert.Error(t, err)
				assert.Zero(t, stub.Sessions)
			} else {
				assert.NoError(t, err)
			}

			assert.Equal(t, tc.wantOut, out.String())
		})
	}
}

func TestReportPrintsTheBuiltReport(t *testing.T) {
	dir := t.TempDir()
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "marker"), nil, 0o600))

	stub := &StubReportBuilder{Report: usage.Report{
		Models: []usage.ModelTotals{{Model: "acme/large-1", Requests: 1, Input: 1000}},
	}}

	var out bytes.Buffer
	app := cli.App{Out: &out, BuildReport: stub.BuildReport}

	err := app.Run([]string{"report", "--local", dir})
	assert.NoError(t, err)

	_, err = fs.Stat(stub.Sessions, "marker")
	assert.NoError(t, err)

	assert.Equal(t, `{"models":[{"model":"acme/large-1","requests":1,"input_tokens":1000,"output_tokens":0,"cache_read_tokens":0,"cache_write_tokens":0}]}`+"\n",
		out.String())
}

func TestReportReturnsBuildErrors(t *testing.T) {
	stub := &StubReportBuilder{Err: errors.New("boom")}
	var out bytes.Buffer
	app := cli.App{Out: &out, BuildReport: stub.BuildReport}

	err := app.Run([]string{"report", "--local", t.TempDir()})
	assert.Error(t, err)
	assert.Equal(t, "", out.String())
}

type StubReportBuilder struct {
	Report   usage.Report
	Err      error
	Sessions fs.FS
}

func (s *StubReportBuilder) BuildReport(sessions fs.FS) (usage.Report, error) {
	s.Sessions = sessions
	return s.Report, s.Err
}
