package policy

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// SchemaVersion is bumped when the JSON policy shape changes incompatibly.
const SchemaVersion = 2

// Action controls observe-only logging vs kernel-side plaintext wipe for a rule.
type Action string

const (
	ActionObserve Action = "observe"
	ActionBlock   Action = "block"
)

// Rule is one substring policy with metadata for alerts and optional BPF blocking.
type Rule struct {
	ID       string `json:"id"`
	Pattern  string `json:"pattern"`
	Severity string `json:"severity"` // low, medium, high, critical
	Action   Action `json:"action"`   // observe | block
}

// Document is the full policy file (v2). Legacy v1 uses only "patterns".
type Document struct {
	SchemaVersion int    `json:"schema_version"`
	Rules         []Rule `json:"rules"`
}

// LoadDocument loads policy from file or returns built-in defaults as a document.
func LoadDocument(policyPath string) (*Document, error) {
	if policyPath == "" {
		return defaultDocument(), nil
	}
	data, err := os.ReadFile(policyPath)
	if err != nil {
		return nil, fmt.Errorf("read policy file: %w", err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse policy JSON: %w", err)
	}

	if _, hasRules := raw["rules"]; hasRules {
		var doc Document
		if err := json.Unmarshal(data, &doc); err != nil {
			return nil, fmt.Errorf("parse policy rules: %w", err)
		}
		if err := validateDocument(&doc); err != nil {
			return nil, err
		}
		return &doc, nil
	}

	// Legacy: { "patterns": ["a","b"] }
	var legacy file
	if err := json.Unmarshal(data, &legacy); err != nil {
		return nil, fmt.Errorf("parse policy patterns: %w", err)
	}
	if len(legacy.Patterns) == 0 {
		return nil, fmt.Errorf("policy file %q: need non-empty patterns or rules", policyPath)
	}
	doc := patternsToDocumentWithPrefix(legacy.Patterns, "legacy")
	if err := validateDocument(doc); err != nil {
		return nil, err
	}
	return doc, nil
}

func defaultDocument() *Document {
	return patternsToDocumentWithPrefix(DefaultPatterns(), "builtin")
}

func patternsToDocument(patterns []string) *Document {
	return patternsToDocumentWithPrefix(patterns, "builtin")
}

func patternsToDocumentWithPrefix(patterns []string, idPrefix string) *Document {
	rules := make([]Rule, len(patterns))
	for i, p := range patterns {
		rules[i] = Rule{
			ID:       fmt.Sprintf("%s-%d", idPrefix, i),
			Pattern:  p,
			Severity: "medium",
			Action:   ActionObserve,
		}
	}
	return &Document{SchemaVersion: SchemaVersion, Rules: rules}
}

func validateDocument(doc *Document) error {
	if doc.SchemaVersion == 0 {
		doc.SchemaVersion = SchemaVersion
	}
	if len(doc.Rules) == 0 {
		return fmt.Errorf("policy: no rules")
	}
	if len(doc.Rules) > MaxPatterns {
		return fmt.Errorf("too many rules: %d (max %d)", len(doc.Rules), MaxPatterns)
	}
	seen := make(map[string]struct{})
	for i, r := range doc.Rules {
		if strings.TrimSpace(r.ID) == "" {
			return fmt.Errorf("rule[%d]: id is required", i)
		}
		if _, ok := seen[r.ID]; ok {
			return fmt.Errorf("duplicate rule id: %q", r.ID)
		}
		seen[r.ID] = struct{}{}
		if r.Pattern == "" {
			return fmt.Errorf("rule[%s]: pattern is empty", r.ID)
		}
		if len(r.Pattern) > MaxPatternBytes {
			return fmt.Errorf("rule[%s]: pattern too long", r.ID)
		}
		switch strings.ToLower(strings.TrimSpace(r.Severity)) {
		case "low", "medium", "high", "critical", "":
		default:
			return fmt.Errorf("rule[%s]: invalid severity %q", r.ID, r.Severity)
		}
		if r.Severity == "" {
			doc.Rules[i].Severity = "medium"
		} else {
			doc.Rules[i].Severity = strings.ToLower(strings.TrimSpace(r.Severity))
		}
		switch r.Action {
		case ActionObserve, ActionBlock, "":
		default:
			return fmt.Errorf("rule[%s]: invalid action %q (use observe or block)", r.ID, r.Action)
		}
		if r.Action == "" {
			doc.Rules[i].Action = ActionObserve
		}
		if doc.Rules[i].Action == ActionBlock && len(doc.Rules[i].Pattern) > MaxBlockPatternBytes {
			return fmt.Errorf("rule[%s]: block pattern must be <= %d bytes (kernel matcher limit)", doc.Rules[i].ID, MaxBlockPatternBytes)
		}
	}
	return nil
}

// BlockRulesForBPF returns up to max rules with action=block (for kernel maps).
func BlockRulesForBPF(doc *Document, max int) []Rule {
	var out []Rule
	for _, r := range doc.Rules {
		if r.Action != ActionBlock {
			continue
		}
		out = append(out, r)
		if len(out) >= max {
			break
		}
	}
	return out
}
