package omp

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Only serverName is relevant. Invalid optional metadata must not cost
// the result its error and unhelpful flags.
type mcpDetails struct {
	serverName *string
}

func (d *mcpDetails) UnmarshalJSON(data []byte) error {
	var details struct{ ServerName *string }
	if err := json.Unmarshal(data, &details); err != nil {
		// An invalid hint, unlike an absent one, rules out guessing.
		d.serverName = new("")
		return nil
	}
	d.serverName = details.ServerName
	return nil
}

var (
	mcpName          = regexp.MustCompile(`^[a-z0-9]+(_[a-z0-9]+)+$`)
	serverIdentifier = regexp.MustCompile(`^[A-Za-z0-9]+([._-][A-Za-z0-9]+)*$`)
)

// omp joins the server and tool with a single underscore. Both parts
// can contain underscores, so only one separator gives a unique split.
func mcpServer(tool string, reported *string) string {
	name, ok := strings.CutPrefix(tool, "mcp__")
	if !ok || len(tool) > 64 || !mcpName.MatchString(name) {
		return ""
	}
	if reported != nil {
		// omp normalizes the tool identifier, not the original server name.
		if !serverIdentifier.MatchString(*reported) {
			return ""
		}
		prefix := strings.ToLower(*reported)
		prefix = strings.ReplaceAll(prefix, "-", "_")
		prefix = strings.ReplaceAll(prefix, ".", "_")
		if !strings.HasPrefix(name, prefix+"_") {
			return ""
		}
		return *reported
	}
	server, suffix, _ := strings.Cut(name, "_")
	if strings.Contains(suffix, "_") {
		return ""
	}
	return server
}
