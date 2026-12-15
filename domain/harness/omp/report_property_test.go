package omp_test

import (
	"reflect"
	"testing"
	"testing/fstest"

	"pgregory.net/rapid"

	"github.com/nirjan-dev/lucius/domain/harness/omp"
	"github.com/nirjan-dev/lucius/domain/usage"
)

// singleSession is one main session file: a header, then lines.
func singleSession(ls []string) fstest.MapFS {
	return fstest.MapFS{mainSessionPath: file(append([]string{header1}, ls...)...)}
}

// mustReport runs omp.Report and fails the case on an error.
func mustReport(t *rapid.T, sessions fstest.MapFS) usage.Report {
	report, err := omp.Report(sessions, usage.Period{})
	if err != nil {
		t.Fatalf("Report: %v", err)
	}
	return report
}

// Parsing written omp lines gives back what was written: the report equals
// usage.Totals over the generated requests. Covers the provider/model join,
// both request kinds and cost rounding.
func TestPropertyReportAgreesWithTotals(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		rs := requestLinesGen().Draw(t, "requests")

		got := mustReport(t, singleSession(lines(rs))).Models
		if want := usage.Totals(requests(rs)); !reflect.DeepEqual(want, got) {
			t.Fatalf("report differs from the requests written\nwant: %+v\ngot:  %+v", want, got)
		}
	})
}

// Spreading the same request lines over several session files, main and
// subagent, gives the same report as one file.
func TestPropertySplittingIntoFilesChangesNothing(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		ls := lines(requestLinesGen().Draw(t, "requests"))

		one := mustReport(t, singleSession(ls))
		split := mustReport(t, splitAcrossFiles(t, ls))
		if !reflect.DeepEqual(one, split) {
			t.Fatalf("splitting changed the report\none file: %+v\nsplit:    %+v", one, split)
		}
	})
}

// Lines that are not requests, an unfinished last line and files that are
// not sessions never change the report.
func TestPropertyNoiseChangesNothing(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		ls := lines(requestLinesGen().Draw(t, "requests"))

		noisy := append([]string{header1}, insertNoise(t, ls)...)
		noisy = append(noisy, unfinishedLineGen().Draw(t, "unfinished last line"))
		sessions := withNotSessions(fstest.MapFS{mainSessionPath: unterminated(noisy...)})

		clean := mustReport(t, singleSession(ls))
		if got := mustReport(t, sessions); !reflect.DeepEqual(clean, got) {
			t.Fatalf("noise changed the report\nclean: %+v\nnoisy: %+v", clean, got)
		}
	})
}
