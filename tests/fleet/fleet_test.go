// Package fleet holds simulations for many-PID / churn scenarios (no eBPF).
// Run: go test ./tests/fleet/... -v
// Heavy test is skipped under -short.
package fleet_test

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"

	"github.com/cloudflare/ahocorasick"

	"spectral-mesh/internal/policy"
	"spectral-mesh/internal/rollbuf"
)

// TestManyPIDPrune simulates a node with many short-lived TLS clients: buffers exist for more PIDs than still appear under /proc.
func TestManyPIDPrune(t *testing.T) {
	root := t.TempDir()
	const tracked = 2000
	const alive = 1000
	aliveSet := make(map[uint32]struct{}, alive)
	for len(aliveSet) < alive {
		pid := uint32(30000 + rand.IntN(500_000))
		if _, ok := aliveSet[pid]; ok {
			continue
		}
		aliveSet[pid] = struct{}{}
		if err := os.Mkdir(filepath.Join(root, fmt.Sprintf("%d", pid)), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	st := rollbuf.New()
	for pid := range aliveSet {
		st.AppendChunk(pid, []byte("noise"))
	}
	for i := 0; i < tracked-alive; i++ {
		st.AppendChunk(uint32(800_000+i), []byte("ghost-data"))
	}

	if st.TrackedPIDs() != tracked {
		t.Fatalf("tracked: want %d got %d", tracked, st.TrackedPIDs())
	}
	n, err := st.PruneDead(root)
	if err != nil {
		t.Fatal(err)
	}
	if n != tracked-alive {
		t.Fatalf("pruned: want %d got %d", tracked-alive, n)
	}
	if st.TrackedPIDs() != alive {
		t.Fatalf("after prune: want %d got %d", alive, st.TrackedPIDs())
	}
}

// TestChurnRounds simulates repeated discovery intervals: proc set changes, prune follows.
func TestChurnRounds(t *testing.T) {
	root := t.TempDir()
	fb := policyBytes(t)
	matcher := ahocorasick.NewMatcher(fb)

	st := rollbuf.New()
	for round := 0; round < 20; round++ {
		for i := 0; i < 50; i++ {
			pid := uint32(1000*round + i)
			if err := os.Mkdir(filepath.Join(root, fmt.Sprintf("%d", pid)), 0o755); err != nil {
				t.Fatal(err)
			}
			buf := st.AppendChunk(pid, []byte(`Authorization: Bearer `))
			_, _ = rollbuf.MatchPatterns(matcher, buf, fb)
		}
		if _, err := st.PruneDead(root); err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir(root)
		if err != nil {
			t.Fatal(err)
		}
		for i, e := range entries {
			if i%2 == 0 {
				_ = os.RemoveAll(filepath.Join(root, e.Name()))
			}
		}
	}
}

func policyBytes(t *testing.T) [][]byte {
	t.Helper()
	patterns, err := policy.Load("")
	if err != nil {
		t.Fatal(err)
	}
	fb := make([][]byte, len(patterns))
	for i := range patterns {
		fb[i] = []byte(patterns[i])
	}
	return fb
}

// TestLargeFleetPruneStress is a heavier analogue of a busy node (skip with -short).
func TestLargeFleetPruneStress(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	root := t.TempDir()
	const remain = 8000
	const ghosts = 15000
	for i := range remain {
		pid := uint32(5000 + i)
		if err := os.Mkdir(filepath.Join(root, fmt.Sprintf("%d", pid)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	st := rollbuf.New()
	for i := range remain {
		pid := uint32(5000 + i)
		st.AppendChunk(pid, []byte("ok"))
	}
	for i := range ghosts {
		st.AppendChunk(uint32(900_000+i), []byte("ghost"))
	}
	n, err := st.PruneDead(root)
	if err != nil {
		t.Fatal(err)
	}
	if n != ghosts {
		t.Fatalf("pruned: want %d got %d", ghosts, n)
	}
	if st.TrackedPIDs() != remain {
		t.Fatalf("remaining tracked: want %d got %d", remain, st.TrackedPIDs())
	}
}
