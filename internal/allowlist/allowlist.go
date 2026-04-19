package allowlist

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// List skips alerts for processes whose comm matches a prefix (host sensor) and/or User-Agent prefix (edge).
type List struct {
	prefixes   []string
	uaPrefixes []string
}

type file struct {
	CommPrefixes      []string `json:"comm_prefixes"`
	UserAgentPrefixes []string `json:"user_agent_prefixes"`
}

// Load reads allowlist JSON or returns empty (no skipping).
func Load(path string) (*List, error) {
	if strings.TrimSpace(path) == "" {
		return &List{prefixes: nil, uaPrefixes: nil}, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("allowlist: %w", err)
	}
	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("allowlist parse: %w", err)
	}
	var p, ua []string
	for _, s := range f.CommPrefixes {
		s = strings.TrimSpace(s)
		if s != "" {
			p = append(p, s)
		}
	}
	for _, s := range f.UserAgentPrefixes {
		s = strings.TrimSpace(s)
		if s != "" {
			ua = append(ua, s)
		}
	}
	return &List{prefixes: p, uaPrefixes: ua}, nil
}

// Skip returns true if comm should not generate alerts (matches a prefix).
func (l *List) Skip(comm string) bool {
	for _, pre := range l.prefixes {
		if strings.HasPrefix(comm, pre) {
			return true
		}
	}
	return false
}

// SkipUserAgent returns true if the HTTP User-Agent should not generate alerts (edge).
func (l *List) SkipUserAgent(userAgent string) bool {
	if l == nil {
		return false
	}
	for _, pre := range l.uaPrefixes {
		if strings.HasPrefix(userAgent, pre) {
			return true
		}
	}
	return false
}
