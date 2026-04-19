package rollbuf_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/cloudflare/ahocorasick"

	"spectral-mesh/internal/rollbuf"
)

func TestPruneDead(t *testing.T) {
	root := t.TempDir()
	for _, pid := range []uint32{1, 2, 3, 100} {
		if err := os.Mkdir(filepath.Join(root, fmt.Sprintf("%d", pid)), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	st := rollbuf.New()
	_ = st.AppendChunk(1, []byte("ok"))
	_ = st.AppendChunk(2, []byte("ok"))
	_ = st.AppendChunk(999, []byte("ghost"))

	n, err := st.PruneDead(root)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("removed %d, want 1", n)
	}
	if st.TrackedPIDs() != 2 {
		t.Fatalf("tracked %d", st.TrackedPIDs())
	}
}

func TestMatchPatterns_redacts(t *testing.T) {
	pats := [][]byte{[]byte("secret")}
	m := ahocorasick.NewMatcher(pats)
	ok, red := rollbuf.MatchPatterns(m, []byte("prefix secret suffix"), pats)
	if !ok || string(red) != "prefix ****** suffix" {
		t.Fatalf("got ok=%v red=%q", ok, red)
	}
}

func TestAppendChunk_rollsAtMax(t *testing.T) {
	st := rollbuf.New()
	chunk := make([]byte, rollbuf.MaxRollBytes+100)
	for i := range chunk {
		chunk[i] = 'x'
	}
	buf := st.AppendChunk(1, chunk)
	if len(buf) != rollbuf.MaxRollBytes {
		t.Fatalf("len %d", len(buf))
	}
}
