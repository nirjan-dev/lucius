package omp

import (
	"encoding/json"
	"io/fs"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

// readSkill is called only after identifying a read tool call. A bad
// argument must not discard the call or its request's usage.
func readSkill(data []byte) string {
	var block struct {
		Arguments struct{ Path skillName }
	}
	if json.Unmarshal(data, &block) != nil {
		return ""
	}
	return string(block.Arguments.Path)
}

// The path is transient. Only the skill name survives decoding.
type skillName string

func (name *skillName) UnmarshalJSON(data []byte) error {
	var path string
	if err := json.Unmarshal(data, &path); err != nil {
		return err
	}
	resource, ok := strings.CutPrefix(path, "skill://")
	if !ok {
		return nil
	}
	skill, _, _ := strings.Cut(resource, "/")
	if !validSkillName(skill) {
		return nil
	}
	// Reject traversal rather than cleaning it into a different resource.
	decoded, err := url.PathUnescape(resource)
	if err != nil || !fs.ValidPath(decoded) {
		return nil
	}
	if strings.ContainsAny(decoded, `\?#`) || strings.IndexFunc(decoded, unicode.IsControl) >= 0 {
		return nil
	}
	*name = skillName(strings.Clone(skill))
	return nil
}

// Agent Skills names are 1–64 characters with single internal hyphens.
func validSkillName(name string) bool {
	if name == "" || utf8.RuneCountInString(name) > 64 {
		return false
	}
	if strings.HasPrefix(name, "-") || strings.HasSuffix(name, "-") || strings.Contains(name, "--") {
		return false
	}
	for _, r := range name {
		if r == '-' || unicode.IsNumber(r) {
			continue
		}
		if !unicode.IsLetter(r) || unicode.ToLower(r) != r {
			return false
		}
	}
	return true
}
