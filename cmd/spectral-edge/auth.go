package main

import (
	"crypto/subtle"
	"net/http"
	"strings"
)

func checkAPIKey(w http.ResponseWriter, r *http.Request, apiKey string) bool {
	if apiKey == "" {
		return true
	}
	ak := []byte(apiKey)
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Api-Key")), ak) == 1 {
		return true
	}
	auth := r.Header.Get("Authorization")
	if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
		tok := strings.TrimSpace(auth[7:])
		if subtle.ConstantTimeCompare([]byte(tok), ak) == 1 {
			return true
		}
	}
	http.Error(w, "unauthorized", http.StatusUnauthorized)
	return false
}
