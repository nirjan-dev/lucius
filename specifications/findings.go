package specifications

import (
	"testing"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/usage"
)

// FindingsSpecification starts a Lucius with no sessions for each example.
func FindingsSpecification(t *testing.T, start func(t *testing.T) Lucius) {
	everyKind := []usage.FindingKind{
		usage.CostlyFeaturesKind, usage.LongConversationsKind, usage.DominantSessionsKind,
		usage.HeavyOverheadKind, usage.FailedRequestsKind,
	}

	t.Run("sessions with every problem", func(t *testing.T) {
		lucius := start(t)
		assert.NoError(t, lucius.Ship(sessionsWithEveryProblem()))

		found, unjudged, err := lucius.Findings()
		assert.NoError(t, err)
		assert.Equal(t, everyKind, found)
		assert.Zero(t, unjudged)
	})

	t.Run("nothing found in sessions without problems", func(t *testing.T) {
		lucius := start(t)
		assert.NoError(t, lucius.Ship(sessionsWithoutProblems()))

		found, unjudged, err := lucius.Findings()
		assert.NoError(t, err)
		assert.Zero(t, found)
		assert.Zero(t, unjudged)
	})

	t.Run("three sessions are too few to judge", func(t *testing.T) {
		lucius := start(t)
		assert.NoError(t, lucius.Ship(happyPathSessions(t)))

		found, unjudged, err := lucius.Findings()
		assert.NoError(t, err)
		assert.Zero(t, found)
		assert.Equal(t, everyKind, unjudged)
	})
}
