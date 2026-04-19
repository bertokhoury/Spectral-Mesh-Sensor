package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// responseRecorder captures HTTP status for access logs.
type responseRecorder struct {
	http.ResponseWriter
	status int
}

func (r *responseRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func withAccessLog(logger *slog.Logger, skipHealth bool, inner http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if skipHealth && (path == "/healthz" || path == "/readyz") {
			inner.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		rec := &responseRecorder{ResponseWriter: w, status: 200}
		inner.ServeHTTP(rec, r)
		rid := r.Header.Get("X-Request-Id")
		logger.Info("http_access",
			"method", r.Method,
			"path", path,
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
			"request_id", rid,
			"client_ip", clientIP(r, nil),
		)
	})
}

func withRequestID(generateIfMissing bool, generatedCounter prometheus.Counter, inner http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rid := strings.TrimSpace(r.Header.Get("X-Request-Id"))
		if rid == "" && generateIfMissing {
			rid = randomRequestID()
			r.Header.Set("X-Request-Id", rid)
			if generatedCounter != nil {
				generatedCounter.Inc()
			}
		}
		if rid != "" {
			w.Header().Set("X-Request-Id", rid)
		}
		inner.ServeHTTP(w, r)
	})
}

func randomRequestID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("t%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}
