package main

import (
	"sync"
	"time"
)

// alertLimiter enforces a sliding window cap on policy alerts (global and per-PID). Zero max values mean unlimited.
type alertLimiter struct {
	mu sync.Mutex
	// window is [windowStart, windowStart+windowDur)
	windowStart  time.Time
	windowDur    time.Duration
	globalCount  int
	perPID       map[uint32]int
	maxGlobal    int
	maxPerPID    int
	droppedTotal int64
}

func newAlertLimiter(window time.Duration, maxGlobal, maxPerPID int) *alertLimiter {
	if maxGlobal < 0 {
		maxGlobal = 0
	}
	if maxPerPID < 0 {
		maxPerPID = 0
	}
	return &alertLimiter{
		windowStart: time.Now(),
		windowDur:   window,
		perPID:      make(map[uint32]int),
		maxGlobal:   maxGlobal,
		maxPerPID:   maxPerPID,
	}
}

// allow returns false if this alert should be suppressed (rate limited).
func (a *alertLimiter) allow(pid uint32) bool {
	if a.maxGlobal == 0 && a.maxPerPID == 0 {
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
		clear(a.perPID)
	}
	if a.maxGlobal > 0 && a.globalCount >= a.maxGlobal {
		a.droppedTotal++
		return false
	}
	if a.maxPerPID > 0 {
		if a.perPID[pid] >= a.maxPerPID {
			a.droppedTotal++
			return false
		}
		a.perPID[pid]++
	}
	if a.maxGlobal > 0 {
		a.globalCount++
	}
	return true
}
