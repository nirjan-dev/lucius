package cli_test

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/adapters/cli"
	"github.com/nirjan-dev/lucius/domain/usage"
)

// emptyContextJSON is the context section of a report with no requests.
const emptyContextJSON = `"context":{"tool_definitions":{"tokens":0,"share_bps":0,"requests":0},"instructions":{"tokens":0,"share_bps":0,"requests":0},"messages":{"tokens":0,"share_bps":0,"requests":0},"harness_calls":{"tokens":0,"share_bps":0,"requests":0},"unknown":{"tokens":0,"share_bps":0,"requests":0},"prompt_tokens":0,"compactions":{"count":0,"tokens_before":0,"tokens_after":0}}`

// emptyModelsCLIOutput is what report prints when the built report has no
// models and covers all time.
const emptyModelsCLIOutput = `{"models":[],"period":{"from":null,"to":null},` + emptyContextJSON + "}\n"

func TestReport(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name    string
		args    []string
		wantErr bool
		wantOut string
	}{
		{"json report", []string{"report", "--local", dir, "--format", "json"}, false, emptyModelsCLIOutput},
		{"--local=dir form, default format", []string{"report", "-local=" + dir}, false, emptyModelsCLIOutput},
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

func TestReportSince(t *testing.T) {
	// The clock reads a fraction of a second past 10:30; periods end at
	// 10:30:01, because the CLI rounds up to a whole second.
	now := time.Date(2026, 12, 15, 10, 30, 0, 750_000_000, time.UTC)
	clock := func() time.Time { return now }
	lastPeriod := func(ago time.Duration) usage.Period {
		to := time.Date(2026, 12, 15, 10, 30, 1, 0, time.UTC)
		from := to.Add(-ago)
		return usage.Period{From: &from, To: &to}
	}

	t.Run("a clock on a whole second is not rounded", func(t *testing.T) {
		onTheSecond := time.Date(2026, 12, 15, 10, 30, 0, 0, time.UTC)
		stub := &StubReportBuilder{}
		app := cli.App{Out: &bytes.Buffer{}, BuildReport: stub.BuildReport, Now: func() time.Time { return onTheSecond }}

		assert.NoError(t, app.Run([]string{"report", "--local", t.TempDir(), "--since", "1h"}))
		from := onTheSecond.Add(-time.Hour)
		assert.Equal(t, usage.Period{From: &from, To: &onTheSecond}, stub.Period)
	})

	t.Run("builds the report for the period a listed value names", func(t *testing.T) {
		cases := []struct {
			since []string
			want  usage.Period
		}{
			{nil, usage.Period{}},
			{[]string{"--since", "1h"}, lastPeriod(time.Hour)},
			{[]string{"--since", "24h"}, lastPeriod(24 * time.Hour)},
			{[]string{"--since", "2d"}, lastPeriod(2 * 24 * time.Hour)},
			{[]string{"--since", "3d"}, lastPeriod(3 * 24 * time.Hour)},
			{[]string{"--since", "7d"}, lastPeriod(7 * 24 * time.Hour)},
			{[]string{"--since=14d"}, lastPeriod(14 * 24 * time.Hour)},
			{[]string{"--since", "30d"}, lastPeriod(30 * 24 * time.Hour)},
			{[]string{"--since", "90d"}, lastPeriod(90 * 24 * time.Hour)},
		}
		for _, tc := range cases {
			var out bytes.Buffer
			stub := &StubReportBuilder{}
			app := cli.App{Out: &out, BuildReport: stub.BuildReport, Now: clock}

			err := app.Run(append([]string{"report", "--local", t.TempDir()}, tc.since...))
			assert.NoError(t, err, "%q", tc.since)
			assert.Equal(t, tc.want, stub.Period, "%q", tc.since)
			assert.Equal(t, emptyModelsCLIOutput, out.String(), "%q", tc.since)
		}
	})

	t.Run("rejects any other value without building a report", func(t *testing.T) {
		for _, since := range []string{
			"1y",         // years were left out on purpose
			"12h",        // a well-formed duration that isn't listed
			"1d",         // 24h spelled another way
			"7D",         // values are case-sensitive
			"-7d",        // no negative periods
			"yesterday",  // not a duration
			"7",          // no unit
			"2026-12-01", // dates are out of scope
			"",           // an empty value is not the same as no flag
		} {
			var out bytes.Buffer
			stub := &StubReportBuilder{}
			app := cli.App{Out: &out, BuildReport: stub.BuildReport, Now: clock}

			err := app.Run([]string{"report", "--local", t.TempDir(), "--since=" + since})
			assert.Error(t, err, "%q", since)
			assert.Zero(t, stub.Sessions, "%q", since)
			assert.Equal(t, "", out.String(), "%q", since)
		}
	})
}

func TestReportPrintsTheBuiltReport(t *testing.T) {
	dir := t.TempDir()
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "marker"), nil, 0o600))

	stub := &StubReportBuilder{Report: usage.Report{
		Models: []usage.ModelTotals{{
			Model: "acme/large-1", Requests: 1, Input: 1000, TotalTokens: 1000,
			Cost: 99_650_000, CacheHitRate: 5679,
		}},
	}}

	var out bytes.Buffer
	app := cli.App{Out: &out, BuildReport: stub.BuildReport}

	err := app.Run([]string{"report", "--local", dir})
	assert.NoError(t, err)

	_, err = fs.Stat(stub.Sessions, "marker")
	assert.NoError(t, err)

	assert.Equal(t,
		`{"models":[{"model":"acme/large-1","requests":1,"input_tokens":1000,"output_tokens":0,"cache_read_tokens":0,"cache_write_tokens":0,"total_tokens":1000,"cost_usd":0.09965,"cache_hit_rate_bps":5679}],"period":{"from":null,"to":null},`+emptyContextJSON+"}\n",
		out.String())
}

func TestReportPrintsThePeriodTheReportCovers(t *testing.T) {
	from := time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC)
	to := time.Date(2026, 12, 15, 10, 30, 0, 250_000_000, time.UTC)
	stub := &StubReportBuilder{Report: usage.Report{Period: usage.Period{From: &from, To: &to}}}

	var out bytes.Buffer
	app := cli.App{Out: &out, BuildReport: stub.BuildReport}

	assert.NoError(t, app.Run([]string{"report", "--local", t.TempDir()}))
	// RFC 3339 in UTC, with fractions of a second only when there are any.
	assert.Contains(t, out.String(), `"period":{"from":"2026-12-15T09:30:00Z","to":"2026-12-15T10:30:00.25Z"}`)
}

func TestReportReturnsBuildErrors(t *testing.T) {
	stub := &StubReportBuilder{Err: errors.New("boom")}
	var out bytes.Buffer
	app := cli.App{Out: &out, BuildReport: stub.BuildReport}

	err := app.Run([]string{"report", "--local", t.TempDir()})
	assert.Error(t, err)
	assert.Equal(t, "", out.String())
}

func TestReportPrintsCostInDollars(t *testing.T) {
	cases := []struct {
		cost usage.NanoUSD
		want string
	}{
		{0, `0`},
		{1, `0.000000001`},
		{4_800_000, `0.0048`},
		{1_000_000_000, `1`},
		{1_234_500_000_000, `1234.5`},
	}
	for _, tc := range cases {
		t.Run(tc.want, func(t *testing.T) {
			stub := &StubReportBuilder{Report: usage.Report{Models: []usage.ModelTotals{{Model: "m", Cost: tc.cost}}}}
			var out bytes.Buffer
			app := cli.App{Out: &out, BuildReport: stub.BuildReport}

			assert.NoError(t, app.Run([]string{"report", "--local", t.TempDir()}))
			assert.Contains(t, out.String(), `"cost_usd":`+tc.want+`,`)
		})
	}
}

type StubReportBuilder struct {
	Report   usage.Report
	Err      error
	Sessions fs.FS
	Period   usage.Period
}

func (s *StubReportBuilder) BuildReport(sessions fs.FS, period usage.Period) (usage.Report, error) {
	s.Sessions, s.Period = sessions, period
	return s.Report, s.Err
}
