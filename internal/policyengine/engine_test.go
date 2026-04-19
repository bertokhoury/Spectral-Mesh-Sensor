package policyengine

import (
	"testing"

	"spectral-mesh/internal/policy"
)

func TestEngineScanHit(t *testing.T) {
	doc := &policy.Document{
		SchemaVersion: policy.SchemaVersion,
		Rules: []policy.Rule{
			{ID: "a", Pattern: "needle", Severity: "high", Action: policy.ActionObserve},
		},
	}
	e, err := New(doc)
	if err != nil {
		t.Fatal(err)
	}
	res := e.Scan([]byte("prefix needle suffix"))
	if !res.Matched {
		t.Fatal("expected match")
	}
	if res.Primary.ID != "a" {
		t.Fatalf("primary id: got %q", res.Primary.ID)
	}
	if len(res.MatchedIDs) != 1 || res.MatchedIDs[0] != "a" {
		t.Fatalf("matched ids: %#v", res.MatchedIDs)
	}
}

func TestEngineScanMiss(t *testing.T) {
	doc := &policy.Document{
		SchemaVersion: policy.SchemaVersion,
		Rules: []policy.Rule{
			{ID: "only", Pattern: "ZZZUNIQUE999", Severity: "low", Action: policy.ActionObserve},
		},
	}
	e, err := New(doc)
	if err != nil {
		t.Fatal(err)
	}
	res := e.Scan([]byte("no sensitive tokens here xyz"))
	if res.Matched {
		t.Fatal("unexpected match")
	}
}
