package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"spectral-mesh/internal/allowlist"
	"spectral-mesh/internal/dedupe"
	"spectral-mesh/internal/policy"
	"spectral-mesh/internal/policyengine"
)

// edgeMuxConfig wires the HTTP API (used by main and tests).
type edgeMuxConfig struct {
	Logger                  *slog.Logger
	Policy                  *policyengine.Holder
	MaxBody                 int64
	ReqCounter              prometheus.Counter
	AlertCounter            prometheus.Counter
	TruncCounter            prometheus.Counter
	AllowlistSkipCounter    prometheus.Counter
	DedupeSuppressedCounter prometheus.Counter
	RateLimitedCounter      prometheus.Counter
	GunzipCounter           prometheus.Counter
	UpstreamURL             *url.URL
	Proxy                   *httputil.ReverseProxy
	RejectOnBlock           bool
	LogRedactedPreview      bool
	LogPayloadSHA256        bool
	MetricsHandler          http.Handler
	Version                 string
	GitCommit               string
	BuildTime               string
	Ready                   *atomic.Bool
	TrustedCIDRs            []netip.Prefix
	Allowlist               *atomic.Pointer[allowlist.List]
	Deduper                 *dedupe.Window
	AlertLimiter            *stringAlertLimiter
	APIKey                  string
	ScanPath                string
	ProxyMountPath          string
	ReqDur                  *prometheus.HistogramVec
	ScanDur                 prometheus.Observer
	GenerateRequestID       bool
	RequestIDGenCounter     prometheus.Counter
	AccessLog               bool
	// HTTPRateLimitWrap, if non-nil, wraps the handler chain before auth (per-IP HTTP rate limit).
	HTTPRateLimitWrap func(http.Handler) http.Handler
}

func observe(h *prometheus.HistogramVec, handler string, start time.Time) {
	if h == nil {
		return
	}
	h.WithLabelValues(handler).Observe(time.Since(start).Seconds())
}

func newEdgeMux(cfg edgeMuxConfig) http.Handler {
	scanPath := strings.TrimSpace(cfg.ScanPath)
	if scanPath == "" {
		scanPath = "/v1/scan"
	}
	mount := strings.TrimSpace(cfg.ProxyMountPath)
	mount = strings.TrimSuffix(mount, "/")

	mux := http.NewServeMux()

	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		t0 := time.Now()
		defer observe(cfg.ReqDur, "healthz", t0)
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, r *http.Request) {
		t0 := time.Now()
		defer observe(cfg.ReqDur, "readyz", t0)
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if cfg.Ready != nil && cfg.Ready.Load() {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok\n"))
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("starting\n"))
	})
	mux.HandleFunc("/version", func(w http.ResponseWriter, r *http.Request) {
		t0 := time.Now()
		defer observe(cfg.ReqDur, "version", t0)
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"version":    cfg.Version,
			"git_commit": cfg.GitCommit,
			"build_time": cfg.BuildTime,
			"component":  "spectral-edge",
		})
	})
	if cfg.MetricsHandler != nil {
		mux.Handle("/metrics", cfg.MetricsHandler)
	}

	mux.HandleFunc(scanPath, func(w http.ResponseWriter, r *http.Request) {
		t0 := time.Now()
		defer observe(cfg.ReqDur, "scan", t0)
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		body, truncated, err := readBodyForScan(r, cfg.MaxBody, cfg.GunzipCounter)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if truncated {
			cfg.TruncCounter.Inc()
			http.Error(w, "body too large", http.StatusRequestEntityTooLarge)
			return
		}
		st := cfg.Policy.Load()
		tScan := time.Now()
		res := st.Scan(body)
		if cfg.ScanDur != nil {
			cfg.ScanDur.Observe(time.Since(tScan).Seconds())
		}
		w.Header().Set("Content-Type", "application/json")
		out := map[string]any{"matched": res.Matched}
		if res.Matched {
			out["rule_id"] = res.Primary.ID
			out["matched_rule_ids"] = res.MatchedIDs
			out["severity"] = res.Primary.Severity
			out["action"] = policyengine.ActionString(res.Primary.Action)
		}
		_ = json.NewEncoder(w).Encode(out)
	})

	proxyHandler := func(w http.ResponseWriter, r *http.Request) {
		t0 := time.Now()
		defer observe(cfg.ReqDur, "proxy", t0)
		if r.URL.Path == "/" && r.Method == http.MethodGet && cfg.Proxy == nil && mount == "" {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = w.Write([]byte("spectral-edge: POST " + scanPath + " with a body to test, or set -upstream to proxy after scanning.\n"))
			return
		}

		cfg.ReqCounter.Inc()

		body, truncated, err := readBodyForScan(r, cfg.MaxBody, cfg.GunzipCounter)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if truncated {
			cfg.TruncCounter.Inc()
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))

		st := cfg.Policy.Load()
		tScan := time.Now()
		res := st.Scan(body)
		if cfg.ScanDur != nil {
			cfg.ScanDur.Observe(time.Since(tScan).Seconds())
		}

		if res.Matched {
			ua := r.UserAgent()
			al := (*allowlist.List)(nil)
			if cfg.Allowlist != nil {
				al = cfg.Allowlist.Load()
			}
			if al != nil && al.SkipUserAgent(ua) {
				cfg.AllowlistSkipCounter.Inc()
			} else {
				cip := clientIP(r, cfg.TrustedCIDRs)
				dedupeKey := cip + ":" + res.Primary.ID
				if cfg.Deduper != nil && !cfg.Deduper.ShouldEmit(dedupeKey) {
					cfg.DedupeSuppressedCounter.Inc()
				} else if cfg.AlertLimiter != nil && !cfg.AlertLimiter.allow(cip) {
					cfg.RateLimitedCounter.Inc()
				} else {
					cfg.AlertCounter.Inc()
					logEdgeAlert(cfg.Logger, r, st.Document(), res, cfg.LogRedactedPreview, cfg.LogPayloadSHA256, body, cfg.TrustedCIDRs)
				}
			}
		}

		if res.Matched && res.Primary.Action == policy.ActionBlock && cfg.RejectOnBlock {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		if cfg.Proxy != nil {
			r.Host = cfg.UpstreamURL.Host
			cfg.Proxy.ServeHTTP(w, r)
			return
		}

		http.NotFound(w, r)
	}

	if mount != "" {
		mux.Handle(mount+"/", http.StripPrefix(mount, http.HandlerFunc(proxyHandler)))
		if cfg.Proxy == nil {
			mux.HandleFunc("/", proxyHandler)
		}
	} else {
		mux.HandleFunc("/", proxyHandler)
	}

	inner := authMiddleware(cfg.APIKey, mux)
	if cfg.HTTPRateLimitWrap != nil {
		inner = cfg.HTTPRateLimitWrap(inner)
	}
	if cfg.GenerateRequestID {
		inner = withRequestID(true, cfg.RequestIDGenCounter, inner)
	}
	if cfg.AccessLog {
		inner = withAccessLog(cfg.Logger, true, inner)
	}
	return inner
}

func authMiddleware(apiKey string, inner http.Handler) http.Handler {
	if apiKey == "" {
		return inner
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/healthz" || path == "/readyz" {
			inner.ServeHTTP(w, r)
			return
		}
		if !checkAPIKey(w, r, apiKey) {
			return
		}
		inner.ServeHTTP(w, r)
	})
}
