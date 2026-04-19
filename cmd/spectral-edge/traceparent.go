package main

import (
	"encoding/hex"
	"net/http"
	"strings"
)

// traceIDFromRequest extracts the W3C trace id (32 hex chars) from the traceparent header, if present.
func traceIDFromRequest(r *http.Request) string {
	tp := strings.TrimSpace(r.Header.Get("traceparent"))
	if tp == "" {
		return ""
	}
	parts := strings.Split(tp, "-")
	if len(parts) < 2 || len(parts[1]) != 32 {
		return ""
	}
	if _, err := hex.DecodeString(parts[1]); err != nil {
		return ""
	}
	return parts[1]
}
