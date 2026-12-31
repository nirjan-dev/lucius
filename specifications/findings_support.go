package specifications

import (
	"fmt"
	"io/fs"
	"strings"
	"testing/fstest"
	"time"
)

// Synthetic sessions for FindingsSpecification, in omp's real line shapes.

// sessionsWithEveryProblem has ten sessions and 56 assistant requests. The
// first session makes 41 of the 50 that succeed, at $0.01 each, plus six that
// fail and a $0.05 prediction. Every prompt is 200,000 tokens: 30,000 of tool
// definitions, 30,000 of instructions and 140,000 of messages.
func sessionsWithEveryProblem() fs.FS {
	sessions := fstest.MapFS{}
	for i := range 10 {
		s := newSyntheticSession(i)
		s.reply(200_000, 60_000, 30_000)
		if i == 0 {
			for range 40 {
				s.reply(200_000, 60_000, 30_000)
			}
			for range 6 {
				s.failedReply()
			}
			s.prediction()
		}
		s.addTo(sessions)
	}
	return sessions
}

// sessionsWithoutProblems has ten equal sessions of six small requests: 5% of
// each prompt is tool definitions and 15% is instructions.
func sessionsWithoutProblems() fs.FS {
	sessions := fstest.MapFS{}
	for i := range 10 {
		s := newSyntheticSession(i)
		for range 6 {
			s.reply(20_000, 4_000, 1_000)
		}
		s.addTo(sessions)
	}
	return sessions
}

type syntheticSession struct {
	number int
	now    time.Time
	lines  []string
}

func newSyntheticSession(number int) *syntheticSession {
	s := &syntheticSession{number: number, now: time.Date(2026, time.November, 2, 10+number, 0, 0, 0, time.UTC)}
	s.add(`{"type":"session","version":3,"id":"synthetic-%d","timestamp":"%s","cwd":"/srv/dev/shop"}`, number, s.timestamp())
	return s
}

// add appends a line, one second after the previous one.
func (s *syntheticSession) add(format string, args ...any) {
	s.lines = append(s.lines, fmt.Sprintf(format, args...))
	s.now = s.now.Add(time.Second)
}

func (s *syntheticSession) timestamp() string { return s.now.Format("2006-01-02T15:04:05.000Z") }

func (s *syntheticSession) entryID() string { return fmt.Sprintf("%d-%d", s.number, len(s.lines)) }

func (s *syntheticSession) reply(prompt, nonMessage, toolSchemas int) {
	s.add(`{"type":"message","id":"%s","timestamp":"%s","message":{"role":"assistant","provider":"acme","model":"large-1","usage":{"input":%d,"output":100,"cacheRead":0,"cacheWrite":0,"cost":{"total":0.01}},"stopReason":"stop","contextSnapshot":{"promptTokens":%d,"nonMessageTokens":%d,"toolSchemaTokens":%d,"compactionEpoch":0}}}`,
		s.entryID(), s.timestamp(), prompt, prompt, nonMessage, toolSchemas)
}

func (s *syntheticSession) failedReply() {
	s.add(`{"type":"message","id":"%s","timestamp":"%s","message":{"role":"assistant","content":[],"provider":"acme","model":"large-1","usage":{"input":0,"output":0,"cacheRead":0,"cacheWrite":0,"cost":{"total":0}},"stopReason":"error"}}`,
		s.entryID(), s.timestamp())
}

func (s *syntheticSession) prediction() {
	s.add(`{"type":"model_usage","id":"%s","timestamp":"%s","purpose":"composer-prediction","provider":"acme","model":"large-1","usage":{"input":200000,"output":20,"cacheRead":0,"cacheWrite":0,"cost":{"total":0.05}}}`,
		s.entryID(), s.timestamp())
}

func (s *syntheticSession) addTo(sessions fstest.MapFS) {
	sessions[fmt.Sprintf("--srv-dev-shop--/synthetic-%d.jsonl", s.number)] = &fstest.MapFile{Data: []byte(strings.Join(s.lines, "\n") + "\n")}
}
