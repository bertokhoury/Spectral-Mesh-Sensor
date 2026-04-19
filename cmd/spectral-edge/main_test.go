package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/prometheus/client_golang/prometheus"

	"spectral-mesh/internal/allowlist"
	"spectral-mesh/internal/policy"
	"spectral-mesh/internal/policyengine"
)

func TestParseLogLevel(t *testing.T) {
	tests := []struct {
		in   string
		want slog.Level
	}{
		{"debug", slog.LevelDebug},
		{"DEBUG", slog.LevelDebug},
		{"warn", slog.LevelWarn},
		{"warning", slog.LevelWarn},
		{"error", slog.LevelError},
		{"info", slog.LevelInfo},
		{"", slog.LevelInfo},
		{"unknown", slog.LevelInfo},
	}
	for _, tc := range tests {
		if got := parseLogLevel(tc.in); got != tc.want {
			t.Fatalf("parseLogLevel(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestReadBodyLimit(t *testing.T) {
	t.Run("empty_body", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/", nil)
		body, trunc, err := readBodyLimit(req, 100)
		if err != nil || trunc || len(body) != 0 {
			t.Fatalf("got body=%v trunc=%v err=%v", body, trunc, err)
		}
	})
	t.Run("within_limit", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("hello"))
		body, trunc, err := readBodyLimit(req, 10)
		if err != nil || trunc || string(body) != "hello" {
			t.Fatalf("got body=%q trunc=%v err=%v", body, trunc, err)
		}
	})
	t.Run("truncated", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("abcdef"))
		_, trunc, err := readBodyLimit(req, 3)
		if err != nil || !trunc {
			t.Fatalf("trunc=%v err=%v", trunc, err)
		}
	})
	t.Run("max_body_zero_uses_default", func(t *testing.T) {
		s := strings.Repeat("x", 100)
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(s))
		body, trunc, err := readBodyLimit(req, 0)
		if err != nil || trunc || len(body) != 100 {
			t.Fatalf("len=%d trunc=%v err=%v", len(body), trunc, err)
		}
	})
}

func TestClientIP(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Forwarded-For", " 203.0.113.1 , 10.0.0.1 ")
	if got := clientIP(req, nil); got != "203.0.113.1" {
		t.Fatalf("X-Forwarded-For: got %q", got)
	}
	req2 := httptest.NewRequest(http.MethodGet, "/", nil)
	req2.Header.Set("X-Real-Ip", " 198.51.100.2 ")
	if got := clientIP(req2, nil); got != "198.51.100.2" {
		t.Fatalf("X-Real-Ip: got %q", got)
	}
	req3 := httptest.NewRequest(http.MethodGet, "/", nil)
	req3.RemoteAddr = "192.0.2.1:12345"
	if got := clientIP(req3, nil); got != "192.0.2.1" {
		t.Fatalf("RemoteAddr: got %q", got)
	}
}

func TestClientIPTrustedProxy(t *testing.T) {
	trusted, err := parseTrustedProxyCIDRs("10.0.0.0/8")
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "10.1.1.1:1234"
	req.Header.Set("X-Forwarded-For", "203.0.113.5, 10.1.1.1")
	if got := clientIP(req, trusted); got != "203.0.113.5" {
		t.Fatalf("trusted proxy: got %q want 203.0.113.5", got)
	}
	req2 := httptest.NewRequest(http.MethodGet, "/", nil)
	req2.RemoteAddr = "198.51.100.1:1234"
	req2.Header.Set("X-Forwarded-For", "203.0.113.9")
	if got := clientIP(req2, trusted); got != "198.51.100.1" {
		t.Fatalf("untrusted peer: got %q want direct 198.51.100.1", got)
	}
}

func testEdgeHandler(t *testing.T, doc *policy.Document, mutate func(*edgeMuxConfig)) http.Handler {
	t.Helper()
	eng, err := policyengine.New(doc)
	if err != nil {
		t.Fatal(err)
	}
	holder := policyengine.NewHolder(eng)
	var alAt atomic.Pointer[allowlist.List]
	alAt.Store(&allowlist.List{})
	discard := slog.New(slog.NewTextHandler(io.Discard, nil))
	reqDur := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "test_edge_http_request_duration_seconds",
	}, []string{"handler"})
	scanDur := prometheus.NewHistogram(prometheus.HistogramOpts{Name: "test_edge_scan_duration_seconds"})
	cfg := edgeMuxConfig{
		Logger:                  discard,
		Policy:                  holder,
		MaxBody:                 4096,
		ReqCounter:              prometheus.NewCounter(prometheus.CounterOpts{Name: "test_edge_http_requests_total"}),
		AlertCounter:            prometheus.NewCounter(prometheus.CounterOpts{Name: "test_edge_policy_alerts_total"}),
		TruncCounter:            prometheus.NewCounter(prometheus.CounterOpts{Name: "test_edge_body_truncated_total"}),
		AllowlistSkipCounter:    prometheus.NewCounter(prometheus.CounterOpts{Name: "test_edge_allowlist_skip"}),
		DedupeSuppressedCounter: prometheus.NewCounter(prometheus.CounterOpts{Name: "test_edge_dedupe"}),
		RateLimitedCounter:      prometheus.NewCounter(prometheus.CounterOpts{Name: "test_edge_rl"}),
		GunzipCounter:           prometheus.NewCounter(prometheus.CounterOpts{Name: "test_edge_gunzip"}),
		Version:                 "test",
		GitCommit:               "abc",
		BuildTime:               "now",
		Ready:                   &atomic.Bool{},
		Allowlist:               &alAt,
		ReqDur:                  reqDur,
		ScanDur:                 scanDur,
	}
	cfg.Ready.Store(true)
	if mutate != nil {
		mutate(&cfg)
	}
	return newEdgeMux(cfg)
}

func TestEdgeMuxHealthzAndVersion(t *testing.T) {
	doc := &policy.Document{
		SchemaVersion: policy.SchemaVersion,
		Rules: []policy.Rule{
			{ID: "r1", Pattern: "x", Severity: "low", Action: policy.ActionObserve},
		},
	}
	h := testEdgeHandler(t, doc, nil)

	t.Run("healthz", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
		if rec.Code != http.StatusOK || rec.Body.String() != "ok\n" {
			t.Fatalf("healthz: %d %q", rec.Code, rec.Body.String())
		}
	})
	t.Run("version", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/version", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("version status %d", rec.Code)
		}
		var m map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
			t.Fatal(err)
		}
		if m["version"] != "test" || m["component"] != "spectral-edge" {
			t.Fatalf("version payload: %#v", m)
		}
	})
}

func TestEdgeMuxReadyz(t *testing.T) {
	doc := &policy.Document{
		SchemaVersion: policy.SchemaVersion,
		Rules:         []policy.Rule{{ID: "r1", Pattern: "x", Severity: "low", Action: policy.ActionObserve}},
	}
	t.Run("not_ready", func(t *testing.T) {
		h := testEdgeHandler(t, doc, func(cfg *edgeMuxConfig) {
			cfg.Ready = &atomic.Bool{}
		})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("readyz: %d", rec.Code)
		}
	})
	t.Run("ready", func(t *testing.T) {
		h := testEdgeHandler(t, doc, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if rec.Code != http.StatusOK || rec.Body.String() != "ok\n" {
			t.Fatalf("readyz: %d %q", rec.Code, rec.Body.String())
		}
	})
}

func TestEdgeMuxV1Scan(t *testing.T) {
	doc := &policy.Document{
		SchemaVersion: policy.SchemaVersion,
		Rules: []policy.Rule{
			{ID: "needle", Pattern: "SECRET", Severity: "high", Action: policy.ActionObserve},
		},
	}
	h := testEdgeHandler(t, doc, nil)

	t.Run("method_not_allowed", func(t *testing.T) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/scan", nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status %d", rec.Code)
		}
	})
	t.Run("no_match", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/scan", strings.NewReader("plain text"))
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
		}
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if out["matched"] != false {
			t.Fatalf("matched: %#v", out)
		}
	})
	t.Run("match", func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/scan", strings.NewReader("my SECRET token"))
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d", rec.Code)
		}
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if out["matched"] != true || out["rule_id"] != "needle" {
			t.Fatalf("payload: %#v", out)
		}
	})
	t.Run("body_too_large", func(t *testing.T) {
		hSmall := testEdgeHandler(t, doc, func(cfg *edgeMuxConfig) {
			cfg.MaxBody = 4
		})
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/scan", strings.NewReader("12345"))
		hSmall.ServeHTTP(rec, req)
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("status %d", rec.Code)
		}
	})
}

func TestEdgeMuxRootHelp(t *testing.T) {
	doc := &policy.Document{
		SchemaVersion: policy.SchemaVersion,
		Rules:         []policy.Rule{{ID: "r1", Pattern: "x", Severity: "low", Action: policy.ActionObserve}},
	}
	h := testEdgeHandler(t, doc, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "POST") {
		t.Fatalf("%d %q", rec.Code, rec.Body.String())
	}
}

func TestEdgeMuxRejectOnBlock(t *testing.T) {
	doc := &policy.Document{
		SchemaVersion: policy.SchemaVersion,
		Rules: []policy.Rule{
			{ID: "blockme", Pattern: "FORBIDDEN", Severity: "critical", Action: policy.ActionBlock},
		},
	}
	h := testEdgeHandler(t, doc, func(cfg *edgeMuxConfig) {
		cfg.RejectOnBlock = true
		cfg.Logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/proxy-path", strings.NewReader("FORBIDDEN payload"))
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestLogEdgeAlert(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	doc := &policy.Document{SchemaVersion: policy.SchemaVersion}
	res := policyengine.Result{
		Matched:    true,
		MatchedIDs: []string{"a", "b"},
		Primary: policy.Rule{
			ID: "a", Pattern: "x", Severity: "high", Action: policy.ActionObserve,
		},
		Redacted: []byte("redact\x00"),
	}
	req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader("body"))
	req.Host = "example.com"
	req.Header.Set("X-Request-Id", "rid-1")
	req.Header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	logEdgeAlert(log, req, doc, res, true, true, []byte("body"), nil)
	if !strings.Contains(buf.String(), "policy_alert") || !strings.Contains(buf.String(), "rid-1") {
		t.Fatalf("log: %s", buf.String())
	}
	if !strings.Contains(buf.String(), "payload_sha256") {
		t.Fatalf("expected sha256 in log: %s", buf.String())
	}
	if !strings.Contains(buf.String(), "4bf92f3577b34da6a3ce929d0e0e4736") {
		t.Fatalf("expected trace_id in log: %s", buf.String())
	}
}

func TestAPIKeyAuth(t *testing.T) {
	doc := &policy.Document{
		SchemaVersion: policy.SchemaVersion,
		Rules:         []policy.Rule{{ID: "r1", Pattern: "x", Severity: "low", Action: policy.ActionObserve}},
	}
	h := testEdgeHandler(t, doc, func(cfg *edgeMuxConfig) {
		cfg.APIKey = "secret-key"
	})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/version", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("version without key: %d", rec.Code)
	}
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/version", nil)
	req2.Header.Set("X-Api-Key", "secret-key")
	h.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("version with key: %d", rec2.Code)
	}
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec3.Code != http.StatusOK {
		t.Fatalf("healthz without key: %d", rec3.Code)
	}
}
