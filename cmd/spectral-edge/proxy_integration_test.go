package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/prometheus/client_golang/prometheus"

	"spectral-mesh/internal/allowlist"
	"spectral-mesh/internal/policy"
	"spectral-mesh/internal/policyengine"
)

// Integration-style tests: in-process reverse proxy to httptest upstream (no external network).

func TestEdgeProxyForwardsToUpstream(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}
		b, _ := io.ReadAll(r.Body)
		_, _ = w.Write([]byte("upstream:" + string(b)))
	}))
	t.Cleanup(upstream.Close)

	u, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := newTestReverseProxy(u)

	doc := &policy.Document{
		SchemaVersion: policy.SchemaVersion,
		Rules: []policy.Rule{
			{ID: "p", Pattern: "Project Ethos", Severity: "low", Action: policy.ActionObserve},
		},
	}
	h := testEdgeHandler(t, doc, func(cfg *edgeMuxConfig) {
		cfg.UpstreamURL = u
		cfg.Proxy = proxy
		cfg.Logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	})

	body := `{"msg":"Project Ethos token"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(body))
	req.RemoteAddr = "127.0.0.1:1234"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %q", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "upstream:") {
		t.Fatalf("expected upstream echo, got %q", rec.Body.String())
	}
}

func TestEdgeProxyUpstreamUnreachable(t *testing.T) {
	u, err := url.Parse("http://127.0.0.1:65432")
	if err != nil {
		t.Fatal(err)
	}
	proxy := newTestReverseProxy(u)

	doc := &policy.Document{
		SchemaVersion: policy.SchemaVersion,
		Rules: []policy.Rule{
			{ID: "p", Pattern: "XYZZY", Severity: "low", Action: policy.ActionObserve},
		},
	}
	h := testEdgeHandler(t, doc, func(cfg *edgeMuxConfig) {
		cfg.UpstreamURL = u
		cfg.Proxy = proxy
		cfg.Logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	})

	req := httptest.NewRequest(http.MethodPost, "/any", strings.NewReader(`plain XYZZY`))
	req.RemoteAddr = "127.0.0.1:1234"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("want 502 bad gateway, got %d body %q", rec.Code, rec.Body.String())
	}
}

func TestEdgeProxyRequestBodyTooLarge(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(upstream.Close)
	u, _ := url.Parse(upstream.URL)
	proxy := newTestReverseProxy(u)

	doc := &policy.Document{
		SchemaVersion: policy.SchemaVersion,
		Rules:         []policy.Rule{{ID: "r", Pattern: "x", Severity: "low", Action: policy.ActionObserve}},
	}
	h := testEdgeHandler(t, doc, func(cfg *edgeMuxConfig) {
		cfg.UpstreamURL = u
		cfg.Proxy = proxy
		cfg.MaxBody = 20
		cfg.Logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	})

	req := httptest.NewRequest(http.MethodPost, "/p", strings.NewReader(strings.Repeat("a", 500)))
	req.RemoteAddr = "127.0.0.1:1"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("want 413, got %d", rec.Code)
	}
}

func TestEdgeScanPathWithGzipBody(t *testing.T) {
	doc := &policy.Document{
		SchemaVersion: policy.SchemaVersion,
		Rules: []policy.Rule{
			{ID: "g", Pattern: "Project Ethos", Severity: "low", Action: policy.ActionObserve},
		},
	}
	gunzip := prometheus.NewCounter(prometheus.CounterOpts{Name: "test_edge_gunzip_integration"})
	h := testEdgeHandler(t, doc, func(cfg *edgeMuxConfig) {
		cfg.GunzipCounter = gunzip
	})

	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	_, _ = gw.Write([]byte(`{"x":"Project Ethos"}`))
	_ = gw.Close()

	req := httptest.NewRequest(http.MethodPost, "/v1/scan", &buf)
	req.Header.Set("Content-Encoding", "gzip")
	req.RemoteAddr = "127.0.0.1:1"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("scan: %d %s", rec.Code, rec.Body.String())
	}
}

func newTestReverseProxy(upstream *url.URL) *httputil.ReverseProxy {
	p := httputil.NewSingleHostReverseProxy(upstream)
	p.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, err error) {
		http.Error(w, "bad gateway", http.StatusBadGateway)
	}
	return p
}

// BenchmarkEdgeProxyThroughput measures scan + reverse-proxy to a local httptest server (in-memory).
func BenchmarkEdgeProxyThroughput(b *testing.B) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	b.Cleanup(upstream.Close)
	u, _ := url.Parse(upstream.URL)
	proxy := newTestReverseProxy(u)

	doc := &policy.Document{
		SchemaVersion: policy.SchemaVersion,
		Rules: []policy.Rule{
			{ID: "bench", Pattern: "needle", Severity: "low", Action: policy.ActionObserve},
		},
	}
	var alAt atomic.Pointer[allowlist.List]
	alAt.Store(&allowlist.List{})
	eng, err := policyengine.New(doc)
	if err != nil {
		b.Fatal(err)
	}
	holder := policyengine.NewHolder(eng)
	discard := slog.New(slog.NewTextHandler(io.Discard, nil))
	reqDur := prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "bench_edge_req"}, []string{"handler"})
	scanDur := prometheus.NewHistogram(prometheus.HistogramOpts{Name: "bench_edge_scan"})

	h := newEdgeMux(edgeMuxConfig{
		Logger:                  discard,
		Policy:                  holder,
		MaxBody:                 1 << 20,
		ReqCounter:              prometheus.NewCounter(prometheus.CounterOpts{Name: "bench_req"}),
		AlertCounter:            prometheus.NewCounter(prometheus.CounterOpts{Name: "bench_alert"}),
		TruncCounter:            prometheus.NewCounter(prometheus.CounterOpts{Name: "bench_trunc"}),
		AllowlistSkipCounter:    prometheus.NewCounter(prometheus.CounterOpts{Name: "bench_skip"}),
		DedupeSuppressedCounter: prometheus.NewCounter(prometheus.CounterOpts{Name: "bench_dedupe"}),
		RateLimitedCounter:      prometheus.NewCounter(prometheus.CounterOpts{Name: "bench_rl"}),
		GunzipCounter:           prometheus.NewCounter(prometheus.CounterOpts{Name: "bench_gunzip"}),
		UpstreamURL:             u,
		Proxy:                   proxy,
		Version:                 "bench",
		GitCommit:               "x",
		BuildTime:               "y",
		Ready:                   &atomic.Bool{},
		Allowlist:               &alAt,
		ReqDur:                  reqDur,
		ScanDur:                 scanDur,
	})
	body := strings.NewReader(`{"k":"needle"}`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		body.Seek(0, 0)
		req := httptest.NewRequest(http.MethodPost, "/v1/messages", body)
		req.RemoteAddr = "127.0.0.1:1"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			b.Fatalf("status %d", rec.Code)
		}
	}
}
