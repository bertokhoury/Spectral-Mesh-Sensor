package allowlist_test

import (
	"os"
	"path/filepath"
	"testing"

	"spectral-mesh/internal/allowlist"
)

func TestLoad_emptyPath(t *testing.T) {
	l, err := allowlist.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if l.Skip("anything") {
		t.Fatal("empty list should not skip")
	}
}

func TestLoad_prefixes(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.json")
	if err := os.WriteFile(p, []byte(`{"comm_prefixes":["kube","  systemd "]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := allowlist.Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if !l.Skip("kube-proxy") {
		t.Fatal("expected kube prefix match")
	}
	if !l.Skip("systemd") {
		t.Fatal("expected systemd prefix after trim")
	}
	if l.Skip("curl") {
		t.Fatal("curl should not match")
	}
}

func TestLoad_fileError(t *testing.T) {
	_, err := allowlist.Load("/nonexistent/allowlist.json")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestLoad_userAgentPrefixes(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.json")
	if err := os.WriteFile(p, []byte(`{"user_agent_prefixes":["InternalBot/"," Zabbix "]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := allowlist.Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if !l.SkipUserAgent("InternalBot/1.0") {
		t.Fatal("expected UA prefix match")
	}
	if !l.SkipUserAgent("Zabbix x") {
		t.Fatal("expected trim + prefix")
	}
	if l.SkipUserAgent("curl/8") {
		t.Fatal("curl should not match")
	}
}
