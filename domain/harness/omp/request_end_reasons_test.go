package omp_test

import (
	"testing"
	"testing/fstest"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/harness/omp"
	"github.com/nirjan-dev/lucius/domain/usage"
)

func TestReportRequestEndReasons(t *testing.T) {
	const (
		failed       = `{"type":"message","id":"r1","timestamp":"2026-11-02T10:01:21.000Z","message":{"role":"assistant","provider":"acme","model":"large-1","stopReason":"error","errorMessage":"Synthetic failure"}}`
		limited      = `{"type":"message","id":"r2","timestamp":"2026-11-02T10:01:22.000Z","message":{"role":"assistant","provider":"acme","model":"large-1","stopReason":"length"}}`
		unrecognised = `{"type":"message","id":"r3","timestamp":"2026-11-02T10:01:23.000Z","message":{"role":"assistant","provider":"acme","model":"large-1","stopReason":"newReason"}}`
		malformed    = `{"type":"message","id":"r4","timestamp":"2026-11-02T10:01:24.000Z","message":{"role":"assistant","provider":"acme","model":"large-1","stopReason":42}}`
	)
	session := file(header1, assistantLarge1WithSnapshot, assistantLarge1Aborted, failed, limited,
		unrecognised, malformed, assistantMedium1, harnessCallSmall1, compaction1)
	period := usage.Period{From: nov2At("10:01:20.000"), To: nov2At("10:02:20.000")}
	got, err := omp.Report(fstest.MapFS{mainSessionPath: session}, period)
	assert.NoError(t, err)

	// The first tool request predates the period. The abort at its start
	// counts, as do replies with no usage or no recognised stop reason.
	want := []usage.RequestEndReasonTotals{
		{Model: "acme/large-1", Reason: "unknown", Requests: 2, Share: 4000},
		{Model: "acme/large-1", Reason: "failed", Requests: 1, Share: 2000},
		{Model: "acme/large-1", Reason: "interrupted", Requests: 1, Share: 2000},
		{Model: "acme/large-1", Reason: "token_limit", Requests: 1, Share: 2000},
		{Model: "acme/medium-1", Reason: "unknown", Requests: 1, Share: 10000},
	}
	assert.Equal(t, want, got.RequestEndReasons)
}
