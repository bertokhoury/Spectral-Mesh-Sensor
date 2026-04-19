package main

import (
	"sync"
	"time"
)

// stringAlertLimiter enforces a sliding window cap on policy alerts (global and per client key). Zero max = unlimited.
type stringAlertLimiter struct {
	mu           sync.Mutex
	windowStart  time.Time
	windowDur    time.Duration
	globalCount  int
	perKey       map[string]int
	maxGlobal    int
	maxPerKey    int
	droppedTotal int64
}

func newStringAlertLimiter(window time.Duration, maxGlobal, maxPerKey int) *stringAlertLimiter {
	if maxGlobal < 0 {
		maxGlobal = 0
	}
	if maxPerKey < 0 {
		maxPerKey = 0
	}
	return &stringAlertLimiter{
		windowStart: time.Now(),
		windowDur:   window,
		perKey:      make(map[string]int),
		maxGlobal:   maxGlobal,
		maxPerKey:   maxPerKey,
	}
}

// allow returns false if this alert should be suppressed (rate limited).
func (a *stringAlertLimiter) allow(clientKey string) bool {
	if a.maxGlobal == 0 && a.maxPerKey == 0 {
		return true
	}
	now := time.Now()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.windowDur <= 0 {
		a.windowDur = time.Minute
	}
	if now.Sub(a.windowStart) >= a.windowDur {
		a.windowStart = now
		a.globalCount = 0
		clear(a.perKey)
	}
	if a.maxGlobal > 0 && a.globalCount >= a.maxGlobal {
		a.droppedTotal++
		return false
	}
	if a.maxPerKey > 0 {
		if a.perKey[clientKey] >= a.maxPerKey {
			a.droppedTotal++
			return false
		}
		a.perKey[clientKey]++
	}
	if a.maxGlobal > 0 {
		a.globalCount++
	}
	return true
}
