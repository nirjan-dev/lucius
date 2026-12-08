package cli_test

import (
	"bytes"
	"testing"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/adapters/cli"
)

func TestReport(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name    string
		args    []string
		wantErr bool
		wantOut string
	}{
		{"json report", []string{"report", "--local", dir, "--format", "json"}, false, `{"usage":[]}`},
		{"--local=dir form, default format", []string{"report", "-local=" + dir}, false, `{"usage":[]}`},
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
			err := cli.Run(tc.args, &out, "test")
			if tc.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}

			assert.Equal(t, tc.wantOut, out.String())
		})
	}
}
