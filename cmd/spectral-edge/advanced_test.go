package main

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"spectral-mesh/internal/allowlist"
	"spectral-mesh/internal/dedupe"
	"spectral-mesh/internal/policy"
	"spectral-mesh/internal/policyengine"
)

func TestDedupeSuppressesRepeatedAlert(t *testing.T) {
	doc := &policy.Document{
		SchemaVersion: policy.SchemaVersion,
		Rules: []policy.Rule{
			{ID: "hit", Pattern: "XYZZY", Severity: "high", Action: policy.ActionObserve},
		},
	}
	alertC := prometheus.NewCounter(prometheus.CounterOpts{Name: "adv_alert_total"})
	dedupeC := prometheus.NewCounter(prometheus.CounterOpts{Name: "adv_dedupe_total"})
	d := dedupe.NewWindow(10*time.Minute, 10_000)

	h := testEdgeHandler(t, doc, func(cfg *edgeMuxConfig) {
		cfg.AlertCounter = alertC
		cfg.DedupeSuppressedCounter = dedupeC
		cfg.Deduper = d
		cfg.Logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	})

	r1 := httptest.NewRequest(http.MethodPost, "/p", strings.NewReader(`payload XYZZY`))
	r1.RemoteAddr = "192.0.2.10:1234"
	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, r1)
	if rec1.Code != http.StatusNotFound {
		t.Fatalf("first: status %d", rec1.Code)
	}
	if testutil.ToFloat64(alertC) != 1 {
		t.Fatalf("alert count got %v want 1", testutil.ToFloat64(alertC))
	}
	if testutil.ToFloat64(dedupeC) != 0 {
		t.Fatalf("dedupe got %v want 0", testutil.ToFloat64(dedupeC))
	}

	r2 := httptest.NewRequest(http.MethodPost, "/p", strings.NewReader(`payload XYZZY`))
	r2.RemoteAddr = "192.0.2.10:1234"
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, r2)

	if testutil.ToFloat64(alertC) != 1 {
		t.Fatalf("alert after dedupe got %v want 1", testutil.ToFloat64(alertC))
	}
	if testutil.ToFloat64(dedupeC) != 1 {
		t.Fatalf("dedupe count got %v want 1", testutil.ToFloat64(dedupeC))
	}
}

func TestAllowlistSkipsAlertMetric(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "al.json")
	if err := os.WriteFile(p, []byte(`{"user_agent_prefixes":["EdgeTestUA/"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	al, err := allowlist.Load(p)
	if err != nil {
		t.Fatal(err)
	}
	var alAt atomic.Pointer[allowlist.List]
	alAt.Store(al)

	doc := &policy.Document{
		SchemaVersion: policy.SchemaVersion,
		Rules: []policy.Rule{
			{ID: "hit", Pattern: "SECRET", Severity: "high", Action: policy.ActionObserve},
		},
	}
	alertC := prometheus.NewCounter(prometheus.CounterOpts{Name: "adv_alert2"})
	skipC := prometheus.NewCounter(prometheus.CounterOpts{Name: "adv_skip2"})

	h := testEdgeHandler(t, doc, func(cfg *edgeMuxConfig) {
		cfg.AlertCounter = alertC
		cfg.AllowlistSkipCounter = skipC
		cfg.Allowlist = &alAt
		cfg.Logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	})

	r := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(`SECRET`))
	r.Header.Set("User-Agent", "EdgeTestUA/1.0")
	r.RemoteAddr = "192.0.2.1:1"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)

	if testutil.ToFloat64(skipC) != 1 {
		t.Fatalf("allowlist skip got %v want 1", testutil.ToFloat64(skipC))
	}
	if testutil.ToFloat64(alertC) != 0 {
		t.Fatalf("alert got %v want 0", testutil.ToFloat64(alertC))
	}
}

func TestGlobalRateLimitSuppressesAlert(t *testing.T) {
	doc := &policy.Document{
		SchemaVersion: policy.SchemaVersion,
		Rules: []policy.Rule{
			{ID: "hit", Pattern: "RATE", Severity: "high", Action: policy.ActionObserve},
		},
	}
	alertC := prometheus.NewCounter(prometheus.CounterOpts{Name: "adv_alert3"})
	rlC := prometheus.NewCounter(prometheus.CounterOpts{Name: "adv_rl3"})
	lim := newStringAlertLimiter(time.Minute, 1, 0)

	h := testEdgeHandler(t, doc, func(cfg *edgeMuxConfig) {
		cfg.AlertCounter = alertC
		cfg.RateLimitedCounter = rlC
		cfg.AlertLimiter = lim
		cfg.Logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	})

	do := func(ip string) {
		r := httptest.NewRequest(http.MethodPost, "/z", strings.NewReader(`RATE`))
		r.RemoteAddr = ip + ":1"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
	}
	do("192.0.2.1")
	do("192.0.2.2")

	if testutil.ToFloat64(alertC) != 1 {
		t.Fatalf("alerts got %v want 1", testutil.ToFloat64(alertC))
	}
	if testutil.ToFloat64(rlC) != 1 {
		t.Fatalf("rate limit got %v want 1", testutil.ToFloat64(rlC))
	}
}

func TestCustomScanPath(t *testing.T) {
	doc := &policy.Document{
		SchemaVersion: policy.SchemaVersion,
		Rules: []policy.Rule{
			{ID: "n", Pattern: "Z", Severity: "low", Action: policy.ActionObserve},
		},
	}
	h := testEdgeHandler(t, doc, func(cfg *edgeMuxConfig) {
		cfg.ScanPath = "/internal/scan"
	})

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/scan", strings.NewReader("a")))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("/v1/scan should 404, got %d", rec.Code)
	}

	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, httptest.NewRequest(http.MethodPost, "/internal/scan", strings.NewReader("Z")))
	if rec2.Code != http.StatusOK {
		t.Fatalf("custom scan: %d", rec2.Code)
	}
}

func TestBearerAuth(t *testing.T) {
	doc := &policy.Document{
		SchemaVersion: policy.SchemaVersion,
		Rules:         []policy.Rule{{ID: "r1", Pattern: "x", Severity: "low", Action: policy.ActionObserve}},
	}
	h := testEdgeHandler(t, doc, func(cfg *edgeMuxConfig) {
		cfg.APIKey = "tok"
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/version", nil)
	req.Header.Set("Authorization", "Bearer tok")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("bearer: %d", rec.Code)
	}
}

func TestMetricsHandlerWithRegistry(t *testing.T) {
	eng, err := policyengine.New(&policy.Document{
		SchemaVersion: policy.SchemaVersion,
		Rules:         []policy.Rule{{ID: "r", Pattern: "a", Severity: "low", Action: policy.ActionObserve}},
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := prometheus.NewRegistry()
	c := prometheus.NewCounter(prometheus.CounterOpts{Name: "spectral_edge_http_requests_total", Help: "t"})
	reg.MustRegister(c)

	var alAt atomic.Pointer[allowlist.List]
	alAt.Store(&allowlist.List{})

	h := newEdgeMux(edgeMuxConfig{
		Logger:       slog.New(slog.NewTextHandler(io.Discard, nil)),
		Policy:       policyengine.NewHolder(eng),
		MaxBody:      1024,
		ReqCounter:   c,
		AlertCounter: prometheus.NewCounter(prometheus.CounterOpts{Name: "spectral_edge_policy_alerts_total"}),
		TruncCounter: prometheus.NewCounter(prometheus.CounterOpts{Name: "spectral_edge_body_truncated_total"}),
		AllowlistSkipCounter: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "spectral_edge_policy_alerts_allowlist_skipped_total",
		}),
		DedupeSuppressedCounter: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "spectral_edge_policy_alerts_dedupe_suppressed_total",
		}),
		RateLimitedCounter: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "spectral_edge_policy_alerts_rate_limited_total",
		}),
		GunzipCounter: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "spectral_edge_request_body_gunzip_total",
		}),
		MetricsHandler: promhttp.HandlerFor(reg, promhttp.HandlerOpts{Registry: reg}),
		Version:        "v",
		GitCommit:      "c",
		BuildTime:      "t",
		Ready:          func() *atomic.Bool { var b atomic.Bool; b.Store(true); return &b }(),
		Allowlist:      &alAt,
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("metrics: %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "spectral_edge_http_requests_total") {
		if len(body) > 400 {
			body = body[:400] + "..."
		}
		t.Fatalf("expected metric name in body: %s", body)
	}
}
