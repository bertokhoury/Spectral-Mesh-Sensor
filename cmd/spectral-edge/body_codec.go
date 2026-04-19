package main

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"strings"

	"github.com/prometheus/client_golang/prometheus"
)

// readBodyForScan reads the request body up to max bytes, then optionally gunzips when
// Content-Encoding is gzip (or x-gzip).
func readBodyForScan(r *http.Request, max int64, gunzipCounter prometheus.Counter) (body []byte, truncated bool, err error) {
	raw, truncated, err := readBodyLimit(r, max)
	if err != nil || truncated || len(raw) == 0 {
		return raw, truncated, err
	}
	enc := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Encoding")))
	if enc != "gzip" && enc != "x-gzip" {
		return raw, false, nil
	}
	gr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, false, err
	}
	defer gr.Close()
	out, err := io.ReadAll(io.LimitReader(gr, max+1))
	if err != nil {
		return nil, false, err
	}
	if int64(len(out)) > max {
		return nil, true, nil
	}
	if gunzipCounter != nil {
		gunzipCounter.Inc()
	}
	return out, false, nil
}
