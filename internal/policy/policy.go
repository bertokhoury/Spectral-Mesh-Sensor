package policy

import (
	"fmt"
)

// Limits for untrusted JSON policy files (defaults are far below these).
const (
	MaxPatterns     = 8192
	MaxPatternBytes = 1024
)

// MaxBlockPatternsInBPF is the maximum block rules synced into the BPF program (see bpf/scrubber.c).
const MaxBlockPatternsInBPF = 8

// MaxBlockPatternBytes is the maximum length of a block pattern in BPF (must match scrubber.c MAX_BLOCK_PAT_LEN).
// Kept small so the verifier stays under its instruction budget; observe rules allow longer patterns.
const MaxBlockPatternBytes = 16

type file struct {
	Patterns []string `json:"patterns"`
}

// ValidatePatterns checks pattern count and length for policy loads.
func ValidatePatterns(patterns []string) error {
	if len(patterns) > MaxPatterns {
		return fmt.Errorf("too many patterns: %d (max %d)", len(patterns), MaxPatterns)
	}
	for i, s := range patterns {
		if len(s) > MaxPatternBytes {
			return fmt.Errorf("pattern[%d] length %d exceeds max %d", i, len(s), MaxPatternBytes)
		}
	}
	return nil
}

// DefaultPatterns returns the built-in policy when no file path is passed to LoadDocument.
func DefaultPatterns() []string {
	return []string{
		"Project Ethos",
		"Internal-Secret",
		"SSN",
		"-----BEGIN",
		"PRIVATE KEY",
		"BEGIN RSA PRIVATE",
		"BEGIN OPENSSH PRIVATE",
		"BEGIN EC PRIVATE",
		"Bearer ",
		"Authorization:",
		"Basic ",
		"api_key",
		"API_KEY",
		"secret_key",
		"SECRET_KEY",
		"access_token",
		"refresh_token",
		"client_secret",
		"CLIENT_SECRET",
		"private_key",
		"PRIVATE_KEY",
		"password",
		"passwd",
		"AWS_ACCESS_KEY_ID",
		"AWS_SECRET_ACCESS_KEY",
		"AZURE_CLIENT_SECRET",
		"GOOGLE_APPLICATION_CREDENTIALS",
		"ghp_",
		"gho_",
		"github_pat_",
		"xoxb-",
		"xoxa-",
		"sk-proj-",
		"sk-ant-api",
		"sk-svcacct-",
		"credit card",
		"CREDIT_CARD",
		"passport",
		"tax id",
		"routing number",
		"attorney-client",
		"attorney work product",
		"TOP SECRET",
	}
}

// Load returns pattern strings only (backward compatible). Prefer LoadDocument for rules metadata.
func Load(policyPath string) ([]string, error) {
	doc, err := LoadDocument(policyPath)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(doc.Rules))
	for i, r := range doc.Rules {
		out[i] = r.Pattern
	}
	return out, nil
}
