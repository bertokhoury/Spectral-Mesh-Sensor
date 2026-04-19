package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
)

func TestHTTPRateLimitMiddleware_429(t *testing.T) {
	lim := newIPHTTPRateLimiter(2, 1) // 2 rps, burst 1 → second request in same instant may 429
	var c prometheus.Counter
	c = prometheus.NewCounter(prometheus.CounterOpts{Name: "test_http_rl"})
	mw := httpRateLimitMiddleware(nil, lim, c, nil)
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := mw(inner)

	req := httptest.NewRequest(http.MethodGet, "/v1/scan", nil)
	req.RemoteAddr = "192.0.2.1:1234"
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("first request: %d", rr.Code)
	}

	rr2 := httptest.NewRecorder()
	h.ServeHTTP(rr2, req)
	if rr2.Code != http.StatusTooManyRequests {
		t.Fatalf("second request: want 429, got %d", rr2.Code)
	}
}

func TestHTTPRateLimitMiddleware_HealthExempt(t *testing.T) {
	lim := newIPHTTPRateLimiter(0.001, 1) // very low; still must allow health
	var c prometheus.Counter
	c = prometheus.NewCounter(prometheus.CounterOpts{Name: "test_http_rl2"})
	mw := httpRateLimitMiddleware(nil, lim, c, nil)
	n := 0
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { n++ })
	h := mw(inner)
	for i := 0; i < 5; i++ {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		req.RemoteAddr = "192.0.2.2:1234"
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusOK {
			t.Fatalf("healthz %d: %d", i, rr.Code)
		}
	}
	if n != 5 {
		t.Fatalf("inner called %d times", n)
	}
}

func TestHTTPRateLimitMiddleware_nilLimiter(t *testing.T) {
	mw := httpRateLimitMiddleware(nil, nil, nil, nil)
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})
	h := mw(inner)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusTeapot {
		t.Fatalf("got %d", rr.Code)
	}
}
