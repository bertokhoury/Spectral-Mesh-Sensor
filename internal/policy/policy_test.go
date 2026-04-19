package policy_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"spectral-mesh/internal/policy"
)

func TestLoad_default(t *testing.T) {
	p, err := policy.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if len(p) < 10 {
		t.Fatalf("expected default list, got len %d", len(p))
	}
}

func TestLoad_file(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "p.json")
	if err := os.WriteFile(path, []byte(`{"patterns":["alpha","beta"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := policy.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(p) != 2 || p[0] != "alpha" || p[1] != "beta" {
		t.Fatalf("got %v", p)
	}
}

func TestValidatePatterns_tooLong(t *testing.T) {
	long := strings.Repeat("a", policy.MaxPatternBytes+1)
	err := policy.ValidatePatterns([]string{long})
	if err == nil {
		t.Fatal("expected error for oversized pattern")
	}
}

func TestBlockRulesForBPF(t *testing.T) {
	doc := &policy.Document{
		SchemaVersion: policy.SchemaVersion,
		Rules: []policy.Rule{
			{ID: "a", Pattern: "x", Action: policy.ActionObserve},
			{ID: "b", Pattern: "y", Action: policy.ActionBlock},
			{ID: "c", Pattern: "z", Action: policy.ActionBlock},
		},
	}
	got := policy.BlockRulesForBPF(doc, 8)
	if len(got) != 2 || got[0].ID != "b" {
		t.Fatalf("got %+v", got)
	}
}

func TestLoadDocument_v2(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "v2.json")
	raw := `{"schema_version":2,"rules":[{"id":"r1","pattern":"alpha","severity":"low","action":"observe"},{"id":"r2","pattern":"beta","severity":"critical","action":"block"}]}`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := policy.LoadDocument(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Rules) != 2 || doc.Rules[1].Action != policy.ActionBlock {
		t.Fatalf("unexpected doc: %+v", doc.Rules)
	}
}

func TestLoad_rejectsEmptyPatterns(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(path, []byte(`{"patterns":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := policy.Load(path); err == nil {
		t.Fatal("expected error")
	}
}
