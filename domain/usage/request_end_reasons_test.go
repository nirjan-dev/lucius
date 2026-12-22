package usage_test

import (
	"testing"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/usage"
)

func TestRequestEndReasonsOf(t *testing.T) {
	requests := []usage.Request{
		{Model: "beta", EndReason: usage.FinishedReason},
		{Model: "alpha", EndReason: usage.InterruptedReason},
		{Model: "alpha", EndReason: usage.RequestedToolsReason},
		{Model: "alpha", Purpose: "title"},
		{Model: "beta", EndReason: usage.FinishedReason},
		{Model: "alpha", EndReason: usage.FailedReason},
		{Model: "beta", EndReason: usage.FailedReason},
		{Model: "beta", EndReason: usage.FinishedReason},
	}

	// Alpha's three assistant requests split 10,000 basis points equally.
	// The first reason in name order gets the remaining point. Beta's
	// four requests have their own denominator, even for the same reason.
	want := []usage.RequestEndReasonTotals{
		{Model: "alpha", Reason: "failed", Requests: 1, Share: 3334},
		{Model: "alpha", Reason: "interrupted", Requests: 1, Share: 3333},
		{Model: "alpha", Reason: "requested_tools", Requests: 1, Share: 3333},
		{Model: "beta", Reason: "finished", Requests: 3, Share: 7500},
		{Model: "beta", Reason: "failed", Requests: 1, Share: 2500},
	}
	assert.Equal(t, want, usage.RequestEndReasonsOf(requests))
}
