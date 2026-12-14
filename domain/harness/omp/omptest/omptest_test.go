package omptest_test

import (
	"testing"
	"testing/fstest"
	"time"

	"github.com/alecthomas/assert/v2"

	"github.com/nirjan-dev/lucius/domain/harness/omp/omptest"
)

const (
	sessionFile = "--srv-dev-app--/2026-11-02T10-00-00-000Z_s1.jsonl"
	changesFile = "--srv-dev-app--/2026-11-02T10-00-00-000Z_s1/changes.jsonl"
	blobFile    = "--srv-dev-app--/2026-11-02T10-00-00-000Z_s1/blobs/b1"
)

// sessions has a time under every key and in both formats omp uses. Its
// latest time is the change at 2026-11-03T09:00:41.000Z.
var sessions = fstest.MapFS{
	sessionFile: {Data: []byte(
		`{"type":"title","updatedAt":"2026-11-02T10:00:31.000Z","pad":"   "}` + "\n" +
			`{"type":"session","timestamp":"2026-11-02T10:00:00.000Z","parentSession":"/s/2026-11-01T09-00-00-000Z_s0.jsonl"}` + "\n" +
			`{"type":"message","timestamp":"2026-11-02T10:00:30.000Z","message":{"timestamp":1793613606000,"usage":{"input":1234567890123.5,"output":20}}}` + "\n" +
			`{"type":"custom","data":{"createdAt":"2026-11-02T10:00:40.250Z","total":17936136060001}}` + "\n",
	)},
	changesFile: {Data: []byte(`{"type":"change","at":"2026-11-03T09:00:41.000Z"}` + "\n")},
	blobFile:    {Data: []byte(`"2026-11-02T10:00:00.000Z"`)},
}

func TestShiftedSessions(t *testing.T) {
	// Every time moves by the same 7 days; the epoch value by 604,800,000 ms.
	// Numbers that aren't 13-digit integers, file paths and files other than
	// .jsonl stay as they are.
	want := fstest.MapFS{
		sessionFile: {Data: []byte(
			`{"type":"title","updatedAt":"2026-11-09T10:00:31.000Z","pad":"   "}` + "\n" +
				`{"type":"session","timestamp":"2026-11-09T10:00:00.000Z","parentSession":"/s/2026-11-01T09-00-00-000Z_s0.jsonl"}` + "\n" +
				`{"type":"message","timestamp":"2026-11-09T10:00:30.000Z","message":{"timestamp":1794218406000,"usage":{"input":1234567890123.5,"output":20}}}` + "\n" +
				`{"type":"custom","data":{"createdAt":"2026-11-09T10:00:40.250Z","total":17936136060001}}` + "\n",
		)},
		changesFile: {Data: []byte(`{"type":"change","at":"2026-11-10T09:00:41.000Z"}` + "\n")},
		blobFile:    {Data: []byte(`"2026-11-02T10:00:00.000Z"`)},
	}

	t.Run("moves the latest time to newest and every other time with it", func(t *testing.T) {
		got, err := omptest.ShiftedSessions(sessions, time.Date(2026, 11, 10, 9, 0, 41, 0, time.UTC))
		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("drops the part of newest finer than a millisecond", func(t *testing.T) {
		got, err := omptest.ShiftedSessions(sessions, time.Date(2026, 11, 10, 9, 0, 41, 999_999, time.UTC))
		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("fails when there is no time to shift", func(t *testing.T) {
		_, err := omptest.ShiftedSessions(fstest.MapFS{blobFile: sessions[blobFile]}, time.Now())
		assert.Error(t, err)
	})
}
