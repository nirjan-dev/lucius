package specifications

import (
	"io/fs"
	"testing"
	"time"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/usage"
)

type Lucius interface {
	// Ship delivers sessions as if they had just been recorded: the newest
	// request in them finished at the moment they are shipped.
	Ship(sessions fs.FS) error
	Report() (usage.Report, error)
	ReportForTheLast(period time.Duration) (usage.Report, error)
	// Findings names the rules that found something and the rules that
	// lacked the evidence to judge.
	Findings() (found, unjudged []usage.FindingKind, err error)
}

func ReportSpecification(t *testing.T, lucius Lucius) {
	// The happy path has two projects: shop, which finished about a day
	// before blog, and blog, which holds the newest request.
	err := lucius.Ship(happyPathSessions(t))
	assert.NoError(t, err)

	// With no period, the report counts every request and tool call.
	report, err := lucius.Report()
	assert.NoError(t, err)
	assert.Equal(t, everyRequest, report.Models)
	assertPeriodHasNoStartOrEnd(t, report.Period)
	assert.Equal(t, everyRequestContext, report.Context)
	assert.Equal(t, everyHarnessCall, report.HarnessCalls)
	assert.Equal(t, everyTool, report.Tools)
	assert.Equal(t, everyRequestEndReason, report.RequestEndReasons)
	assert.Equal(t, everyReasoningEffort, report.Reasoning)
	assert.Equal(t, everySessionGroup, report.SessionGroups)
	assertSessions(t, everySession, report.Sessions)

	// Only the blog session made requests and tool calls in the last hour.
	report, err = lucius.ReportForTheLast(time.Hour)
	assert.NoError(t, err)
	assert.Equal(t, blogRequestsOnly, report.Models)
	assertPeriodStartsAgoAndEndsNow(t, time.Hour, report.Period)
	assert.Equal(t, blogRequestsOnlyContext, report.Context)
	assert.Equal(t, blogHarnessCallsOnly, report.HarnessCalls)
	assert.Equal(t, blogToolsOnly, report.Tools)
	assert.Equal(t, blogRequestEndReasonsOnly, report.RequestEndReasons)
	assert.Equal(t, blogReasoningOnly, report.Reasoning)
	assert.Equal(t, blogSessionGroupsOnly, report.SessionGroups)
	assertSessions(t, blogSessionOnly, report.Sessions)
}
