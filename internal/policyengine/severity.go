package policyengine

import (
	"strings"

	"spectral-mesh/internal/policy"
)

func severityRank(s string) int {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "critical":
		return 4
	case "high":
		return 3
	case "medium":
		return 2
	case "low":
		return 1
	default:
		return 0
	}
}

func pickPrimaryRule(indices []int, rules []policy.Rule) policy.Rule {
	best := rules[indices[0]]
	br := severityRank(best.Severity)
	for _, ix := range indices[1:] {
		if ix < 0 || ix >= len(rules) {
			continue
		}
		r := rules[ix]
		if sr := severityRank(r.Severity); sr > br {
			best = r
			br = sr
		}
	}
	return best
}

// RuleIDs returns distinct rule ids for the given Aho–Corasick pattern indices.
func RuleIDs(indices []int, rules []policy.Rule) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, ix := range indices {
		if ix < 0 || ix >= len(rules) {
			continue
		}
		id := rules[ix].ID
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// ActionString returns "block" or "observe" for logs and JSON.
func ActionString(a policy.Action) string {
	if a == policy.ActionBlock {
		return "block"
	}
	return "observe"
}
