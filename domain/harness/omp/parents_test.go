package omp_test

import (
	"testing"
	"testing/fstest"

	"github.com/alecthomas/assert/v2"
	"github.com/nirjan-dev/lucius/domain/harness/omp"
	"github.com/nirjan-dev/lucius/domain/usage"
)

func TestReadSessionsWithoutParentFile(t *testing.T) {
	cases := []struct {
		name     string
		header   string
		parentID string
	}{
		{"direct ID", taskWithParent("s3", "s1"), "s1"},
		{"ID in timestamped filename", taskHeader, "s1"},
		{"legacy subagent", legacyHeader, "s1"},
		{"ID includes an underscore", taskWithParent("s3", "/sessions/2026-11-02T10-00-00-123Z_old_id.jsonl"), "old_id"},
		{"agent filename is not an ID", taskWithParent("s3", "/sessions/Find_Tests.jsonl"), ""},
		{"unrecognised path is not an ID", taskWithParent("s3", "/sessions/private/s1"), ""},
		{"fork has no subagent parent", forkHeader, ""},
		{"continuation has no subagent parent", continuationHeader, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sessions := fstest.MapFS{sessionDir + "Explore.jsonl": file(tc.header, initScout, assistantLarge1)}
			got, err := omp.ReadSessions(sessions, usage.Period{})
			assert.NoError(t, err)
			assert.Equal(t, 1, len(got.Sessions))
			assert.Equal(t, tc.parentID, got.Sessions[0].ParentID)
			assert.Equal(t, 1, len(got.Requests))
			assert.Equal(t, "s3", got.Requests[0].SessionID)
			assert.Equal(t, usage.NanoUSD(14_000_000), got.Requests[0].Cost)
		})
	}
}

func TestReadSessionsNamedParents(t *testing.T) {
	const scoutPath = sessionDir + "Explore.jsonl"
	review := taskWithParent("s4", "/sessions/"+scoutPath)
	cases := []struct {
		name    string
		files   fstest.MapFS
		parents map[string]string
	}{
		{
			name: "nested subagent discovered before its parent",
			files: fstest.MapFS{
				mainSessionPath:                     file(header1),
				scoutPath:                           file(legacyHeader, initScout),
				sessionDir + "Explore/Review.jsonl": file(review, assistantMedium1),
			},
			parents: map[string]string{"s1": "", "s3": "s1", "s4": "s3"},
		},
		{
			name: "parent discovered first, same agent filename in another directory",
			files: fstest.MapFS{
				scoutPath:                   file(taskHeader),
				sessionDir + "Review.jsonl": file(review, assistantMedium1),
				"elsewhere/Explore.jsonl":   file(header2),
			},
			parents: map[string]string{"s2": "", "s3": "s1", "s4": "s3"},
		},
		{
			name: "two matching paths to copies identify one parent",
			files: fstest.MapFS{
				scoutPath:       file(taskHeader),
				"Explore.jsonl": file(taskHeader),
				"Review.jsonl":  file(review, assistantMedium1),
			},
			parents: map[string]string{"s3": "s1", "s4": "s3"},
		},
		{
			name: "a copied file with two headers still has no unique parent ID",
			files: fstest.MapFS{
				"archive/Copy.jsonl": file(header2, taskHeader),
				"work/Copy.jsonl":    file(header2, taskHeader),
				"Review.jsonl":       file(taskWithParent("s4", "/sessions/work/Copy.jsonl"), assistantMedium1),
			},
			parents: map[string]string{"s2": "", "s3": "s1", "s4": ""},
		},
		{
			name: "two matching relative paths leave the parent unresolved",
			files: fstest.MapFS{
				scoutPath:       file(taskHeader),
				"Explore.jsonl": file(header2),
				"Review.jsonl":  file(review, assistantMedium1),
			},
			parents: map[string]string{"s2": "", "s3": "s1", "s4": ""},
		},
		{
			name: "two headers in one matching file leave the parent unresolved",
			files: fstest.MapFS{
				scoutPath:      file(header2, taskHeader),
				"Review.jsonl": file(review, assistantMedium1),
			},
			parents: map[string]string{"s2": "", "s3": "s1", "s4": ""},
		},
		{
			name: "a partial directory name is not a match",
			files: fstest.MapFS{
				"team/Explore.jsonl": file(header2),
				"Review.jsonl":       file(taskWithParent("s4", "/sessions/other-team/Explore.jsonl"), assistantMedium1),
			},
			parents: map[string]string{"s2": "", "s4": ""},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Only the reviewer's request is in the period. It still needs its
			// parent's header, even when that parent made no requests.
			entries, err := omp.ReadSessions(tc.files, usage.Period{From: nov2At("10:02:00.000")})
			assert.NoError(t, err)
			parents := make(map[string]string)
			for _, s := range entries.Sessions {
				parents[s.ID] = s.ParentID
			}
			assert.Equal(t, tc.parents, parents)
		})
	}
}
