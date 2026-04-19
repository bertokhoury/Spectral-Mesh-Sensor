package main

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"spectral-mesh/internal/policyengine"
)

// responseScanTransport wraps an http.RoundTripper to optionally scan upstream response bodies.
type responseScanTransport struct {
	next                 http.RoundTripper
	policy               *policyengine.Holder
	maxBody              int64
	logger               *slog.Logger
	trusted              []netip.Prefix
	logRedacted          bool
	logSHA               bool
	responseAlertCounter prometheus.Counter
	scanDur              prometheus.Observer
	enabled              bool
}

func (t *responseScanTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.next.RoundTrip(req)
	if err != nil || !t.enabled || resp == nil || resp.Body == nil {
		return resp, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp, err
	}
	ct := resp.Header.Get("Content-Type")
	if ct != "" && !stringsHasPrefixFold(ct, "text/") && !stringsHasPrefixFold(ct, "application/json") && !stringsHasPrefixFold(ct, "application/xml") {
		return resp, err
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, t.maxBody+1))
	_ = resp.Body.Close()
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > t.maxBody {
		resp.Body = io.NopCloser(bytes.NewReader(body[:t.maxBody]))
		return resp, nil
	}
	resp.Body = io.NopCloser(bytes.NewReader(body))

	st := t.policy.Load()
	t0 := time.Now()
	res := st.Scan(body)
	if t.scanDur != nil {
		t.scanDur.Observe(time.Since(t0).Seconds())
	}
	if !res.Matched {
		return resp, nil
	}
	if t.responseAlertCounter != nil {
		t.responseAlertCounter.Inc()
	}
	logEdgeAlertWithDirection(t.logger, req, st.Document(), res, t.logRedacted, t.logSHA, body, t.trusted, "response")
	return resp, nil
}

func stringsHasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}
