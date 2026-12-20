package omp

import (
	"regexp"
	"strings"

	"github.com/nirjan-dev/lucius/domain/usage"
)

// sessionSource stays in the parser. Only the resolved parent ID leaves it.
type sessionSource struct {
	file   string // relative to the sessions folder
	parent string // omp's parentSession, never opened
}

// Resolve links after all headers and initializations have been read. A
// subagent can precede its parent, and a legacy link alone isn't delegation.
func resolveParents(sessions []usage.Session, sources map[string]sessionSource) {
	var idsByFile map[string]string
	for i := range sessions {
		s := &sessions[i]
		if s.Kind != usage.SubagentSessionKind {
			continue
		}
		ref := sources[s.ID].parent
		if id, ok := explicitParentID(ref); ok {
			s.ParentID = id
			continue
		}

		// Only named files such as Explore.jsonl need a lookup.
		if idsByFile == nil {
			idsByFile = make(map[string]string, len(sources))
			for id, source := range sources {
				if _, seen := idsByFile[source.file]; seen {
					id = "" // Multiple headers: the file has no unique ID.
				}
				idsByFile[source.file] = id
			}
		}
		s.ParentID = namedParentID(ref, idsByFile)
	}
}

// Main session files are named <timestamp>_<id>.jsonl. An underscore alone
// isn't enough to distinguish one from a named subagent file.
var sessionFileTimestamp = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}-\d{2}-\d{2}-\d{3}Z$`)

// explicitParentID recovers an ID even when the parent file is absent.
func explicitParentID(ref string) (string, bool) {
	stem, file := strings.CutSuffix(ref, ".jsonl")
	if !file {
		return ref, !strings.ContainsAny(ref, `/\`)
	}

	name := stem[strings.LastIndexAny(stem, `/\`)+1:]
	stamp, id, ok := strings.Cut(name, "_")
	if ok && sessionFileTimestamp.MatchString(stamp) {
		// Don't keep the absolute path alive through a substring.
		return strings.Clone(id), true
	}
	return "", false
}

// namedParentID matches a complete discovered file path at a component
// boundary. Both the matching path and its header ID must be unique.
func namedParentID(ref string, idsByFile map[string]string) string {
	var match string
	for {
		if id, ok := idsByFile[ref]; ok {
			if id == "" || match != "" {
				return ""
			}
			match = id
		}
		_, rest, ok := strings.Cut(ref, "/")
		if !ok {
			return match
		}
		ref = rest
	}
}
