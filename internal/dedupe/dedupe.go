package dedupe

import (
	"sync"
	"time"
)

// Window suppresses duplicate (pid, key) emissions within a time window.
type Window struct {
	mu     sync.Mutex
	ttl    time.Duration
	last   map[string]time.Time
	maxEnt int
}

// NewWindow creates a deduper. maxEntries caps map size (oldest evicted approximately).
func NewWindow(ttl time.Duration, maxEntries int) *Window {
	if maxEntries <= 0 {
		maxEntries = 100_000
	}
	return &Window{ttl: ttl, last: make(map[string]time.Time), maxEnt: maxEntries}
}

// ShouldEmit returns false if this key was seen recently inside the window.
func (w *Window) ShouldEmit(key string) bool {
	if w.ttl <= 0 {
		return true
	}
	now := time.Now()
	w.mu.Lock()
	defer w.mu.Unlock()
	if t, ok := w.last[key]; ok && now.Sub(t) < w.ttl {
		return false
	}
	w.last[key] = now
	if len(w.last) > w.maxEnt {
		w.pruneLocked(now)
	}
	return true
}

func (w *Window) pruneLocked(now time.Time) {
	for k, t := range w.last {
		if now.Sub(t) > w.ttl*2 {
			delete(w.last, k)
		}
	}
}
