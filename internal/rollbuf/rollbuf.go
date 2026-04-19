package rollbuf

import (
	"bytes"
	"os"
	"strconv"
	"sync"

	"github.com/cloudflare/ahocorasick"
)

// MaxRollBytes is how many bytes of plaintext per PID we keep across SSL_write chunks.
const MaxRollBytes = 4096

// State holds per-PID TLS plaintext chunks for Aho–Corasick matching.
type State struct {
	mu    sync.Mutex
	byPID map[uint32][]byte
}

// New returns an empty rolling buffer map.
func New() *State {
	return &State{byPID: make(map[uint32][]byte)}
}

// TrackedPIDs returns how many PIDs currently have buffered data.
func (r *State) TrackedPIDs() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.byPID)
}

// AppendChunk stores the chunk and returns a copy of the rolling buffer for matching outside the lock.
func (r *State) AppendChunk(pid uint32, chunk []byte) []byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	buf := append(r.byPID[pid], chunk...)
	if len(buf) > MaxRollBytes {
		buf = buf[len(buf)-MaxRollBytes:]
	}
	r.byPID[pid] = buf
	return append([]byte(nil), buf...)
}

// PruneDead removes entries for PIDs that no longer exist under procRoot.
func (r *State) PruneDead(procRoot string) (removed int, err error) {
	alive, err := ListAlivePIDs(procRoot)
	if err != nil {
		return 0, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for pid := range r.byPID {
		if _, ok := alive[pid]; !ok {
			delete(r.byPID, pid)
			removed++
		}
	}
	return removed, nil
}

// ListAlivePIDs returns PIDs that appear as numeric directories under procRoot.
func ListAlivePIDs(procRoot string) (map[uint32]struct{}, error) {
	entries, err := os.ReadDir(procRoot)
	if err != nil {
		return nil, err
	}
	alive := make(map[uint32]struct{})
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if len(name) == 0 || name[0] < '0' || name[0] > '9' {
			continue
		}
		u, err := strconv.ParseUint(name, 10, 32)
		if err != nil {
			continue
		}
		alive[uint32(u)] = struct{}{}
	}
	return alive, nil
}

// MatchRuleIndices runs the matcher and returns Aho–Corasick pattern indices plus a redacted buffer copy.
func MatchRuleIndices(
	matcher *ahocorasick.Matcher,
	buf []byte,
	forbiddenBytes [][]byte,
) (indices []int, redacted []byte) {
	indices = matcher.Match(buf)
	if len(indices) == 0 {
		return nil, nil
	}
	redacted = make([]byte, len(buf))
	copy(redacted, buf)
	for _, pattern := range forbiddenBytes {
		startSearch := 0
		for {
			idx := bytes.Index(redacted[startSearch:], pattern)
			if idx == -1 {
				break
			}
			absIdx := startSearch + idx
			for i := 0; i < len(pattern); i++ {
				redacted[absIdx+i] = '*'
			}
			startSearch = absIdx + len(pattern)
		}
	}
	return indices, redacted
}

// MatchPatterns runs the matcher and, on hit, returns a redacted copy (patterns masked with '*').
func MatchPatterns(
	matcher *ahocorasick.Matcher,
	buf []byte,
	forbiddenBytes [][]byte,
) (matched bool, redacted []byte) {
	indices, redacted := MatchRuleIndices(matcher, buf, forbiddenBytes)
	return len(indices) > 0, redacted
}
