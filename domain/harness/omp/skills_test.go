package omp_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/alecthomas/assert/v2"

	"github.com/nirjan-dev/lucius/domain/harness/omp"
	"github.com/nirjan-dev/lucius/domain/usage"
)

func TestReadSessionsKeepsOnlySkillNames(t *testing.T) {
	// The first read failed, the second has no result and the third succeeded.
	// Neither a direct skill call nor another tool reading the same URI counts.
	const reply = `{"type":"message","id":"r1","timestamp":"2026-11-02T10:00:30Z","message":{"role":"assistant","content":[` +
		`{"type":"toolCall","id":"a","name":"read","arguments":{"path":"skill://tdd","intent":"synthetic-private-intent"}},` +
		`{"type":"toolCall","id":"b","name":"read","arguments":{"path":"skill://code-review/SKILL.md"}},` +
		`{"type":"toolCall","id":"c","arguments":{"path":"skill://tdd/references/synthetic-private-file.md"},"name":"read"},` +
		`{"type":"toolCall","name":"read","arguments":{"path":"/synthetic-private-dir/file","other":"skill://decoy"}},` +
		`{"type":"toolCall","name":"skill","arguments":{"name":"synthetic-private-name","path":"skill://decoy"}},` +
		`{"type":"toolCall","name":"write","arguments":{"path":"skill://decoy"}}]}}`
	const failed = `{"type":"message","timestamp":"2026-11-02T10:00:31Z","message":{"role":"toolResult","toolCallId":"a","toolName":"read","isError":true}}`
	const success = `{"type":"message","timestamp":"2026-11-02T10:00:32Z","message":{"role":"toolResult","toolCallId":"c","toolName":"read","isError":false}}`
	got, err := omp.ReadSessions(singleSession([]string{reply, failed, success}), usage.Period{})
	assert.NoError(t, err)
	var skills []string
	for _, call := range got.ToolCalls {
		skills = append(skills, call.Skill)
	}
	assert.Equal(t, []string{"tdd", "code-review", "tdd", "", "", ""}, skills)
	assert.NotContains(t, fmt.Sprintf("%+v", got), "synthetic-private")
}

func TestReadSessionsSkillPaths(t *testing.T) {
	longest := strings.Repeat("é", 64)
	cases := []struct {
		name      string
		arguments string
		want      string
	}{
		{"skill file", `{"path":"skill://tdd/SKILL.md"}`, "tdd"},
		{"reference", `{"path":"skill://tdd/references/x.md"}`, "tdd"},
		{"JSON escapes", `{"path":"skill:\/\/go-2\/SKILL.md"}`, "go-2"},
		{"one character", `{"path":"skill://文"}`, "文"},
		{"64 characters", `{"path":"skill://` + longest + `"}`, longest},
		{"too long", `{"path":"skill://` + longest + `x"}`, ""},
		{"embedded URI", `{"path":"prefix/skill://tdd"}`, ""},
		{"empty name", `{"path":"skill://"}`, ""},
		{"missing name", `{"path":"skill:///SKILL.md"}`, ""},
		{"uppercase", `{"path":"skill://TDD"}`, ""},
		{"spaces", `{"path":"skill://two words"}`, ""},
		{"leading hyphen", `{"path":"skill://-tdd"}`, ""},
		{"trailing hyphen", `{"path":"skill://tdd-"}`, ""},
		{"consecutive hyphens", `{"path":"skill://go--test"}`, ""},
		{"parent name", `{"path":"skill://../other"}`, ""},
		{"traversal", `{"path":"skill://tdd/references/../other"}`, ""},
		{"escaped traversal", `{"path":"skill://tdd/%2e%2e/other"}`, ""},
		{"backslash traversal", `{"path":"skill://tdd/..\\other"}`, ""},
		{"bad escape", `{"path":"skill://tdd/%xy"}`, ""},
		{"missing path", `{}`, ""},
		{"wrong path type", `{"path":["skill://tdd"]}`, ""},
		{"wrong arguments type", `"skill://tdd"`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			line := fmt.Sprintf(`{"type":"message","timestamp":"2026-11-02T10:00:30Z","message":{"role":"assistant","content":[{"type":"toolCall","name":"read","arguments":%s}]}}`, tc.arguments)
			got, err := omp.ReadSessions(singleSession([]string{line}), usage.Period{})
			assert.NoError(t, err)
			assert.Equal(t, []usage.ToolCall{{SessionID: "s1", Name: "read", CalledAt: *nov2At("10:00:30.000"), Skill: tc.want}}, got.ToolCalls)
		})
	}
}
