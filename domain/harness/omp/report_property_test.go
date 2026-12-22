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

// Splitting requests across files changes which session owns them, not
// the period or the usage measured across all sessions.
func TestPropertySplittingIntoFilesPreservesAggregateUsage(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		rs := requestLinesGen().Draw(t, "requests")

		one := mustReport(t, singleSession(lines(rs)))
		split := mustReport(t, splitAcrossFiles(t, rs))
		if !reflect.DeepEqual(one.Period, split.Period) {
			t.Fatalf("splitting changed the period\none file: %+v\nsplit:    %+v", one.Period, split.Period)
		}
		if !reflect.DeepEqual(one.Models, split.Models) {
			t.Fatalf("splitting changed models\none file: %+v\nsplit:    %+v", one.Models, split.Models)
		}
		if !reflect.DeepEqual(one.Context, split.Context) {
			t.Fatalf("splitting changed context\none file: %+v\nsplit:    %+v", one.Context, split.Context)
		}
		if !reflect.DeepEqual(one.HarnessCalls, split.HarnessCalls) {
			t.Fatalf("splitting changed harness calls\none file: %+v\nsplit:    %+v", one.HarnessCalls, split.HarnessCalls)
		}
		if !reflect.DeepEqual(one.Tools, split.Tools) {
			t.Fatalf("splitting changed tools\none file: %+v\nsplit:    %+v", one.Tools, split.Tools)
		}
	})
}

func TestPropertyUniqueToolIDsMatchInAnyOrder(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		rs := requestLinesGen().Draw(t, "requests")
		want := make(map[string]*usage.ToolResult)
		for i := range rs {
			if rs[i].callID != "" {
				want[rs[i].callID] = rs[i].wantResult
			}
		}

		shuffled := rapid.Permutation(lines(rs)).Draw(t, "file order")
		entries, err := omp.ReadSessions(singleSession(shuffled), usage.Period{})
		if err != nil {
			t.Fatalf("ReadSessions: %v", err)
		}
		if len(entries.ToolCalls) != len(want) {
			t.Fatalf("got %d tool calls, want %d", len(entries.ToolCalls), len(want))
		}
		for _, call := range entries.ToolCalls {
			result, ok := want[call.ID]
			if !ok || !reflect.DeepEqual(call.Result, result) {
				t.Fatalf("wrong match for %q: got %+v, want %+v", call.ID, call.Result, result)
			}
			delete(want, call.ID)
		}
	})
}

// Ignored lines, an unfinished last line and files that are not sessions
// never change the report.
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
