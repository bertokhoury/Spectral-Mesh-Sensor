package main

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// parseTrustedProxyCIDRs parses comma-separated CIDRs (e.g. "10.0.0.0/8,172.16.0.0/12").
func parseTrustedProxyCIDRs(s string) ([]netip.Prefix, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	var out []netip.Prefix
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		p, err := netip.ParsePrefix(part)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// clientIP returns the client IP for logging and policy. If trusted is empty, legacy behavior:
// prefer X-Forwarded-For (leftmost), then X-Real-Ip, then RemoteAddr. If trusted is non-empty,
// X-Forwarded-For / X-Real-Ip are only used when RemoteAddr (without port) falls inside a trusted CIDR.
func clientIP(r *http.Request, trusted []netip.Prefix) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	remote, err := netip.ParseAddr(host)
	if err != nil {
		return legacyClientIP(r, host)
	}
	if len(trusted) == 0 {
		return legacyClientIP(r, remote.String())
	}
	ok := false
	for _, p := range trusted {
		if p.Contains(remote) {
			ok = true
			break
		}
	}
	if !ok {
		return remote.String()
	}
	if x := r.Header.Get("X-Forwarded-For"); x != "" {
		parts := strings.Split(x, ",")
		for _, part := range parts {
			ip := strings.TrimSpace(part)
			if ip == "" {
				continue
			}
			if a, err := netip.ParseAddr(ip); err == nil {
				return a.String()
			}
		}
	}
	if x := r.Header.Get("X-Real-Ip"); x != "" {
		if a, err := netip.ParseAddr(strings.TrimSpace(x)); err == nil {
			return a.String()
		}
	}
	return remote.String()
}

func legacyClientIP(r *http.Request, fallback string) string {
	if x := r.Header.Get("X-Forwarded-For"); x != "" {
		parts := strings.Split(x, ",")
		if len(parts) > 0 {
			return strings.TrimSpace(parts[0])
		}
	}
	if x := r.Header.Get("X-Real-Ip"); x != "" {
		return strings.TrimSpace(x)
	}
	return fallback
}
