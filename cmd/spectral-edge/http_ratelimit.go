package main

import (
	"log/slog"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"golang.org/x/time/rate"
)

type ipVisitor struct {
	lim  *rate.Limiter
	last time.Time
}

// ipHTTPRateLimiter holds a token-bucket limiter per client IP (see clientIP + trusted CIDRs).
type ipHTTPRateLimiter struct {
	mu       sync.Mutex
	visitors map[string]*ipVisitor
	rps      float64
	burst    int
	stale    time.Duration
}

func newIPHTTPRateLimiter(rps float64, burst int) *ipHTTPRateLimiter {
	if burst < 1 {
		burst = 1
	}
	l := &ipHTTPRateLimiter{
		visitors: make(map[string]*ipVisitor),
		rps:      rps,
		burst:    burst,
		stale:    15 * time.Minute,
	}
	go l.cleanupLoop()
	return l
}

func (l *ipHTTPRateLimiter) cleanupLoop() {
	t := time.NewTicker(2 * time.Minute)
	defer t.Stop()
	for range t.C {
		l.prune()
	}
}

func (l *ipHTTPRateLimiter) prune() {
	cutoff := time.Now().Add(-l.stale)
	l.mu.Lock()
	defer l.mu.Unlock()
	for ip, v := range l.visitors {
		if v.last.Before(cutoff) {
			delete(l.visitors, ip)
		}
	}
}

func (l *ipHTTPRateLimiter) allow(ip string) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	v, ok := l.visitors[ip]
	if !ok {
		v = &ipVisitor{lim: rate.NewLimiter(rate.Limit(l.rps), l.burst)}
		l.visitors[ip] = v
	}
	v.last = now
	return v.lim.Allow()
}

// httpRateLimitMiddleware returns a handler that runs before the wrapped handler (e.g. auth).
// Health routes are exempt. Uses 429 when the per-IP limit is exceeded.
func httpRateLimitMiddleware(trusted []netip.Prefix, lim *ipHTTPRateLimiter, counter prometheus.Counter, logger *slog.Logger) func(http.Handler) http.Handler {
	if lim == nil {
		return func(h http.Handler) http.Handler { return h }
	}
	return func(inner http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			path := r.URL.Path
			if path == "/healthz" || path == "/readyz" {
				inner.ServeHTTP(w, r)
				return
			}
			ip := clientIP(r, trusted)
			if !lim.allow(ip) {
				if counter != nil {
					counter.Inc()
				}
				if logger != nil {
					logger.Debug("http_rate_limited", "client_ip", ip, "path", path)
				}
				w.Header().Set("Retry-After", "1")
				http.Error(w, "too many requests", http.StatusTooManyRequests)
				return
			}
			inner.ServeHTTP(w, r)
		})
	}
}
