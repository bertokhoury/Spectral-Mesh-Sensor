// Command spectral-edge runs policy scanning on HTTP request bodies at the network edge
// (behind a TLS-terminating proxy). Optional reverse-proxy mode forwards to -upstream
// after scanning. See docs/EDGE.md.
package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"spectral-mesh/internal/allowlist"
	"spectral-mesh/internal/dedupe"
	"spectral-mesh/internal/policy"
	"spectral-mesh/internal/policyengine"
)

// Set by Makefile via -ldflags (see `make edge`).
var (
	Version   = "dev"
	GitCommit = "unknown"
	BuildTime = "unknown"
)

func parseLogLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func envOrDefault(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

type instrumentedTransport struct {
	base   http.RoundTripper
	obs    prometheus.Observer
	errors prometheus.Counter
}

func (t *instrumentedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	start := time.Now()
	resp, err := t.base.RoundTrip(req)
	if t.obs != nil {
		t.obs.Observe(time.Since(start).Seconds())
	}
	if err != nil {
		if t.errors != nil {
			t.errors.Inc()
		}
		return nil, err
	}
	return resp, nil
}

func main() {
	listen := flag.String("listen", ":8080", "HTTP listen address (bind localhost in production)")
	policyPath := flag.String("policy", "", "path to policy JSON; omit for built-in defaults")
	upstream := flag.String("upstream", "", "if set, reverse-proxy non-control paths here after scanning (e.g. https://api.openai.com)")
	maxBody := flag.Int64("max-body", 4<<20, "max request body bytes to buffer for scanning")
	logLevel := flag.String("log-level", envOrDefault("LOG_LEVEL", "info"), "log level: debug, info, warn, error")
	logRedactedPreview := flag.Bool("log-redacted-preview", true, "include redacted_preview on policy_alert logs")
	logPayloadSHA256 := flag.Bool("log-payload-sha256", false, "include payload_sha256 on policy_alert logs")
	rejectOnBlock := flag.Bool("reject-on-block-rule", false, "if a match has action block, respond 403 and do not forward to -upstream")
	showVersion := flag.Bool("version", false, "print version and exit")

	readHeaderTimeout := flag.Duration("read-header-timeout", 10*time.Second, "HTTP server ReadHeaderTimeout (0 = default)")
	readTimeout := flag.Duration("read-timeout", 60*time.Second, "HTTP server ReadTimeout (0 = none)")
	writeTimeout := flag.Duration("write-timeout", 120*time.Second, "HTTP server WriteTimeout (0 = none)")
	idleTimeout := flag.Duration("idle-timeout", 120*time.Second, "HTTP server IdleTimeout (0 = none)")
	shutdownTimeout := flag.Duration("shutdown-timeout", 8*time.Second, "graceful shutdown timeout")

	tlsCert := flag.String("tls-cert", "", "path to TLS certificate (PEM); if set, -tls-key is required and server uses HTTPS")
	tlsKey := flag.String("tls-key", "", "path to TLS private key (PEM)")

	apiKey := flag.String("api-key", envOrDefault("SPECTRAL_EDGE_API_KEY", ""), "if set, require X-Api-Key or Authorization: Bearer for all routes except /healthz and /readyz")
	trustedProxyCIDRs := flag.String("trusted-proxy-cidrs", "", "comma-separated CIDRs of reverse proxies; X-Forwarded-For honored only when RemoteAddr is in these nets (empty = legacy trust of X-Forwarded-For)")
	allowlistPath := flag.String("allowlist", "", "optional allowlist JSON (comm_prefixes for mesh; user_agent_prefixes skips edge alerts)")
	alertMaxGlobal := flag.Int("alert-max-per-window", 0, "max policy alerts per window across all clients (0=unlimited)")
	alertMaxPerClient := flag.Int("alert-max-per-client-per-window", 0, "max alerts per client IP per window (0=unlimited)")
	alertWindow := flag.Duration("alert-window", time.Minute, "window for alert rate limits")
	alertDedupeWindow := flag.Duration("alert-dedupe-window", 0, "suppress duplicate alerts for same client IP + rule within this duration (0=off)")
	scanPath := flag.String("scan-path", "/v1/scan", "HTTP path for POST body scan API")
	proxyMountPath := flag.String("proxy-mount-path", "", "if set (e.g. /v1), only paths under this prefix are scanned and proxied; /healthz stays at root")

	metricsListen := flag.String("metrics-listen", "", "if set, expose /metrics only on this address (not on -listen); for Prometheus without API-key on app port")
	generateRequestID := flag.Bool("generate-request-id", false, "if incoming request has no X-Request-Id, generate one and echo it on the response")
	accessLog := flag.Bool("access-log", false, "emit structured http_access logs (method, path, status, duration); skips /healthz and /readyz")
	scanResponses := flag.Bool("scan-responses", false, "when -upstream is set, scan JSON/XML/text response bodies for policy matches (observe-only)")
	tlsClientCA := flag.String("tls-client-ca", "", "optional PEM CA bundle: require and verify client certificates (use with -tls-cert)")
	httpRatelimitRPS := flag.Float64("http-ratelimit-rps", 0, "max sustained HTTP requests per client IP per second (0=disabled); runs before auth; /healthz and /readyz exempt")
	httpRatelimitBurst := flag.Int("http-ratelimit-burst", 0, "token-bucket burst per IP for -http-ratelimit-rps; 0 = auto from RPS")

	flag.Parse()

	if *showVersion {
		fmt.Printf("spectral-edge %s commit=%s built=%s\n", Version, GitCommit, BuildTime)
		os.Exit(0)
	}

	if (*tlsCert == "") != (*tlsKey == "") {
		fmt.Fprintln(os.Stderr, "error: set both -tls-cert and -tls-key, or neither")
		os.Exit(1)
	}
	if strings.TrimSpace(*tlsClientCA) != "" && *tlsCert == "" {
		fmt.Fprintln(os.Stderr, "error: -tls-client-ca requires -tls-cert and -tls-key")
		os.Exit(1)
	}
	if *scanResponses && strings.TrimSpace(*upstream) == "" {
		fmt.Fprintln(os.Stderr, "error: -scan-responses requires -upstream")
		os.Exit(1)
	}
	httpRLBurst := *httpRatelimitBurst
	if *httpRatelimitRPS > 0 {
		if httpRLBurst <= 0 {
			httpRLBurst = max(10, int(*httpRatelimitRPS*2)+1)
		}
		if httpRLBurst < 1 {
			httpRLBurst = 1
		}
	}

	trusted, err := parseTrustedProxyCIDRs(*trustedProxyCIDRs)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error: -trusted-proxy-cidrs:", err)
		os.Exit(1)
	}

	logHandler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: parseLogLevel(*logLevel)})
	logger := slog.New(logHandler)

	doc, err := policy.LoadDocument(*policyPath)
	if err != nil {
		logger.Error("policy_load_failed", "error", err.Error())
		os.Exit(1)
	}
	eng, err := policyengine.New(doc)
	if err != nil {
		logger.Error("policy_build_failed", "error", err.Error())
		os.Exit(1)
	}
	polHolder := policyengine.NewHolder(eng)

	al, err := allowlist.Load(*allowlistPath)
	if err != nil {
		logger.Error("allowlist_load_failed", "error", err.Error())
		os.Exit(1)
	}
	var alHold atomic.Pointer[allowlist.List]
	alHold.Store(al)

	alertLimiter := newStringAlertLimiter(*alertWindow, *alertMaxGlobal, *alertMaxPerClient)
	var deduper *dedupe.Window
	if *alertDedupeWindow > 0 {
		deduper = dedupe.NewWindow(*alertDedupeWindow, 100_000)
	}

	reg := prometheus.NewRegistry()
	reqCounter := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "spectral_edge_http_requests_total",
		Help: "HTTP requests handled on the scan/proxy path (excludes /healthz, /readyz, /version, /metrics).",
	})
	alertCounter := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "spectral_edge_policy_alerts_total",
		Help: "Policy matches logged from edge inspection.",
	})
	truncCounter := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "spectral_edge_body_truncated_total",
		Help: "Requests rejected because body exceeded -max-body.",
	})
	allowlistSkip := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "spectral_edge_policy_alerts_allowlist_skipped_total",
		Help: "Matches skipped due to user_agent allowlist.",
	})
	dedupeSupp := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "spectral_edge_policy_alerts_dedupe_suppressed_total",
		Help: "Matches suppressed by dedupe window.",
	})
	rateLimited := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "spectral_edge_policy_alerts_rate_limited_total",
		Help: "Matches suppressed by alert rate limits.",
	})
	policyReloads := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "spectral_edge_policy_reloads_total",
		Help: "Successful policy reloads (SIGHUP).",
	})
	policyReloadErrs := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "spectral_edge_policy_reload_errors_total",
		Help: "Failed policy reload attempts.",
	})
	upstreamErrs := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "spectral_edge_upstream_errors_total",
		Help: "Upstream round-trip failures when -upstream is set.",
	})
	gunzipCounter := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "spectral_edge_request_body_gunzip_total",
		Help: "Request bodies decompressed from gzip Content-Encoding.",
	})
	reqIDGenCounter := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "spectral_edge_request_id_generated_total",
		Help: "X-Request-Id headers generated when -generate-request-id is on.",
	})
	responseAlertCounter := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "spectral_edge_response_policy_alerts_total",
		Help: "Policy matches logged from upstream response bodies when -scan-responses is on.",
	})

	buckets := []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 30}
	reqDur := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "spectral_edge_http_request_duration_seconds",
		Help:    "HTTP request duration by handler label.",
		Buckets: buckets,
	}, []string{"handler"})
	scanDur := prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "spectral_edge_policy_scan_duration_seconds",
		Help:    "Time to run policy scan on buffered body.",
		Buckets: buckets,
	})
	upstreamDur := prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "spectral_edge_upstream_roundtrip_duration_seconds",
		Help:    "Upstream HTTP round-trip time when proxying.",
		Buckets: buckets,
	})

	collectors := []prometheus.Collector{
		reqCounter, alertCounter, truncCounter, allowlistSkip, dedupeSupp, rateLimited,
		policyReloads, policyReloadErrs, upstreamErrs, gunzipCounter, reqIDGenCounter, responseAlertCounter,
		reqDur, scanDur, upstreamDur,
	}
	var httpReqRateLimited prometheus.Counter
	var httpRLWrap func(http.Handler) http.Handler
	if *httpRatelimitRPS > 0 {
		httpReqRateLimited = prometheus.NewCounter(prometheus.CounterOpts{
			Name: "spectral_edge_http_requests_rate_limited_total",
			Help: "HTTP requests rejected with 429 due to -http-ratelimit-rps (per client IP).",
		})
		collectors = append(collectors, httpReqRateLimited)
		lim := newIPHTTPRateLimiter(*httpRatelimitRPS, httpRLBurst)
		httpRLWrap = httpRateLimitMiddleware(trusted, lim, httpReqRateLimited, logger)
	}
	for _, c := range collectors {
		reg.MustRegister(c)
	}

	var upstreamURL *url.URL
	var proxy *httputil.ReverseProxy
	if strings.TrimSpace(*upstream) != "" {
		upstreamURL, err = url.Parse(*upstream)
		if err != nil || upstreamURL.Scheme == "" || upstreamURL.Host == "" {
			logger.Error("upstream_invalid", "upstream", *upstream)
			os.Exit(1)
		}
		proxy = httputil.NewSingleHostReverseProxy(upstreamURL)
		proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
			args := []any{"error", err.Error(), "upstream", upstreamURL.String()}
			if r != nil && r.URL != nil {
				args = append(args, "method", r.Method, "path", r.URL.Path)
			}
			logger.Error("upstream_error", args...)
			http.Error(w, "bad gateway", http.StatusBadGateway)
		}
		baseTransport := &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   30 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			TLSHandshakeTimeout:   15 * time.Second,
			ResponseHeaderTimeout: 60 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
			MaxIdleConns:          100,
			IdleConnTimeout:       90 * time.Second,
		}
		inst := &instrumentedTransport{base: baseTransport, obs: upstreamDur, errors: upstreamErrs}
		if *scanResponses {
			proxy.Transport = &responseScanTransport{
				next:                 inst,
				policy:               polHolder,
				maxBody:              *maxBody,
				logger:               logger,
				trusted:              trusted,
				logRedacted:          *logRedactedPreview,
				logSHA:               *logPayloadSHA256,
				responseAlertCounter: responseAlertCounter,
				scanDur:              scanDur,
				enabled:              true,
			}
		} else {
			proxy.Transport = inst
		}
	}

	var ready atomic.Bool

	metricsH := promhttp.HandlerFor(reg, promhttp.HandlerOpts{Registry: reg, EnableOpenMetrics: true})
	var mainMetrics http.Handler
	if strings.TrimSpace(*metricsListen) == "" {
		mainMetrics = metricsH
	}

	mux := newEdgeMux(edgeMuxConfig{
		Logger:                  logger,
		Policy:                  polHolder,
		MaxBody:                 *maxBody,
		ReqCounter:              reqCounter,
		AlertCounter:            alertCounter,
		TruncCounter:            truncCounter,
		AllowlistSkipCounter:    allowlistSkip,
		DedupeSuppressedCounter: dedupeSupp,
		RateLimitedCounter:      rateLimited,
		GunzipCounter:           gunzipCounter,
		UpstreamURL:             upstreamURL,
		Proxy:                   proxy,
		RejectOnBlock:           *rejectOnBlock,
		LogRedactedPreview:      *logRedactedPreview,
		LogPayloadSHA256:        *logPayloadSHA256,
		MetricsHandler:          mainMetrics,
		Version:                 Version,
		GitCommit:               GitCommit,
		BuildTime:               BuildTime,
		Ready:                   &ready,
		TrustedCIDRs:            trusted,
		Allowlist:               &alHold,
		Deduper:                 deduper,
		AlertLimiter:            alertLimiter,
		APIKey:                  strings.TrimSpace(*apiKey),
		ScanPath:                *scanPath,
		ProxyMountPath:          *proxyMountPath,
		ReqDur:                  reqDur,
		ScanDur:                 scanDur,
		GenerateRequestID:       *generateRequestID,
		RequestIDGenCounter:     reqIDGenCounter,
		AccessLog:               *accessLog,
		HTTPRateLimitWrap:       httpRLWrap,
	})

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	sigHUP := make(chan os.Signal, 2)
	signal.Notify(sigHUP, syscall.SIGHUP)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-sigHUP:
				if strings.TrimSpace(*policyPath) == "" {
					logger.Warn("policy_reload_ignored", "reason", "set_-policy_to_a_file_to_enable_SIGHUP_reload")
					continue
				}
				doc2, err := policy.LoadDocument(*policyPath)
				if err != nil {
					policyReloadErrs.Inc()
					logger.Error("policy_reload_failed", "error", err.Error())
					continue
				}
				st, err := policyengine.New(doc2)
				if err != nil {
					policyReloadErrs.Inc()
					logger.Error("policy_reload_build_failed", "error", err.Error())
					continue
				}
				polHolder.Store(st)
				policyReloads.Inc()
				logger.Info("policy_reloaded", "rule_count", len(doc2.Rules), "schema_version", doc2.SchemaVersion)

				if strings.TrimSpace(*allowlistPath) != "" {
					al2, err := allowlist.Load(*allowlistPath)
					if err != nil {
						logger.Error("allowlist_reload_failed", "error", err.Error())
					} else {
						alHold.Store(al2)
						logger.Info("allowlist_reloaded")
					}
				}
			}
		}
	}()

	srv := &http.Server{
		Addr:    *listen,
		Handler: mux,
	}
	if *readHeaderTimeout > 0 {
		srv.ReadHeaderTimeout = *readHeaderTimeout
	}
	if *readTimeout > 0 {
		srv.ReadTimeout = *readTimeout
	}
	if *writeTimeout > 0 {
		srv.WriteTimeout = *writeTimeout
	}
	if *idleTimeout > 0 {
		srv.IdleTimeout = *idleTimeout
	}

	var metricsSrv *http.Server
	if ml := strings.TrimSpace(*metricsListen); ml != "" {
		metricsSrv = &http.Server{
			Addr:    ml,
			Handler: metricsH,
		}
		go func() {
			if err := metricsSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				logger.Error("metrics_server", "error", err.Error())
			}
		}()
		logger.Info("metrics_listen", "addr", ml)
	}

	ready.Store(true)
	logger.Info("edge_listen", "addr", *listen, "upstream", strings.TrimSpace(*upstream), "tls", *tlsCert != "", "scan_responses", *scanResponses)

	go func() {
		var err error
		if *tlsCert != "" {
			cert, cerr := tls.LoadX509KeyPair(*tlsCert, *tlsKey)
			if cerr != nil {
				logger.Error("tls_cert_load", "error", cerr.Error())
				os.Exit(1)
			}
			tlsCfg := &tls.Config{
				Certificates: []tls.Certificate{cert},
				MinVersion:   tls.VersionTLS12,
			}
			if caPath := strings.TrimSpace(*tlsClientCA); caPath != "" {
				b, rerr := os.ReadFile(caPath)
				if rerr != nil {
					logger.Error("tls_client_ca_read", "error", rerr.Error())
					os.Exit(1)
				}
				pool := x509.NewCertPool()
				if !pool.AppendCertsFromPEM(b) {
					logger.Error("tls_client_ca_parse", "error", "no certificates in PEM")
					os.Exit(1)
				}
				tlsCfg.ClientCAs = pool
				tlsCfg.ClientAuth = tls.RequireAndVerifyClientCert
			}
			ln, lerr := net.Listen("tcp", *listen)
			if lerr != nil {
				logger.Error("listen", "error", lerr.Error())
				os.Exit(1)
			}
			err = srv.Serve(tls.NewListener(ln, tlsCfg))
		} else {
			err = srv.ListenAndServe()
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http_server", "error", err.Error())
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), *shutdownTimeout)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	if metricsSrv != nil {
		_ = metricsSrv.Shutdown(shutdownCtx)
	}
}

func readBodyLimit(r *http.Request, max int64) (body []byte, truncated bool, err error) {
	if r.Body == nil {
		return nil, false, nil
	}
	defer r.Body.Close()
	if max <= 0 {
		max = 4 << 20
	}
	body, err = io.ReadAll(io.LimitReader(r.Body, max+1))
	if err != nil {
		return nil, false, err
	}
	if int64(len(body)) > max {
		return nil, true, nil
	}
	return body, false, nil
}

func logEdgeAlert(logger *slog.Logger, r *http.Request, doc *policy.Document, res policyengine.Result, logRedacted, logSHA bool, body []byte, trusted []netip.Prefix) {
	logEdgeAlertWithDirection(logger, r, doc, res, logRedacted, logSHA, body, trusted, "request")
}

func logEdgeAlertWithDirection(logger *slog.Logger, r *http.Request, doc *policy.Document, res policyengine.Result, logRedacted, logSHA bool, body []byte, trusted []netip.Prefix, direction string) {
	if doc == nil || !res.Matched {
		return
	}
	args := []any{
		"sensor_kind", "edge",
		"direction", direction,
		"schema_version", doc.SchemaVersion,
		"rule_id", res.Primary.ID,
		"matched_rule_ids", strings.Join(res.MatchedIDs, ","),
		"severity", res.Primary.Severity,
		"action", policyengine.ActionString(res.Primary.Action),
		"bpf_blocking_enabled", false,
		"kernel_wipe_eligible", false,
		"kernel_wipe_applied", false,
		"http_method", r.Method,
		"http_host", r.Host,
		"request_path", r.URL.Path,
		"client_ip", clientIP(r, trusted),
		"request_id", r.Header.Get("X-Request-Id"),
	}
	if tid := traceIDFromRequest(r); tid != "" {
		args = append(args, "trace_id", tid)
	}
	if logSHA {
		sum := sha256.Sum256(body)
		args = append(args, "payload_sha256", hex.EncodeToString(sum[:]))
	}
	if logRedacted {
		args = append(args, "redacted_preview", strings.TrimRight(string(res.Redacted), "\x00"))
	}
	logger.Warn("policy_alert", args...)
}
