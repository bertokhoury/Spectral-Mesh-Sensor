// Package load holds benchmarks for the userspace hot path (policy match + rolling buffer).
// Run: go test ./tests/load/... -bench=. -benchmem -count=5
// These do not load eBPF; they approximate sustained TLS chunk processing rates.
package load_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cloudflare/ahocorasick"

	"spectral-mesh/internal/policy"
	"spectral-mesh/internal/rollbuf"
)

func benchPatterns() ([][]byte, *ahocorasick.Matcher) {
	patterns := policy.DefaultPatterns()
	fb := make([][]byte, len(patterns))
	for i := range patterns {
		fb[i] = []byte(patterns[i])
	}
	return fb, ahocorasick.NewMatcher(fb)
}

// BenchmarkAppendMatch_defaultPolicy simulates many processes feeding TLS-sized chunks through the full matcher.
func BenchmarkAppendMatch_defaultPolicy(b *testing.B) {
	fb, matcher := benchPatterns()
	chunk := []byte(`POST /v1/chat HTTP/1.1\r\nAuthorization: Bearer ` + strings.Repeat("x", 128) + `\r\n\r\n{"prompt":"hi"}`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		st := rollbuf.New()
		pid := uint32(i % 10000)
		buf := st.AppendChunk(pid, chunk)
		_, _ = rollbuf.MatchPatterns(matcher, buf, fb)
	}
}

// BenchmarkAppendMatch_samePID_HTTP2fragments simulates HTTP/2 small writes to one connection (rolling buffer growth).
func BenchmarkAppendMatch_samePID_HTTP2fragments(b *testing.B) {
	fb, matcher := benchPatterns()
	st := rollbuf.New()
	var pid uint32 = 4242
	frag := []byte(`{"a":"`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buf := st.AppendChunk(pid, frag)
		if i%50 == 49 {
			buf = st.AppendChunk(pid, []byte(`sk-proj-REDACT`))
		}
		_, _ = rollbuf.MatchPatterns(matcher, buf, fb)
	}
}

// BenchmarkPrune_10kTracked_5kAlive measures prune when half of the simulated PIDs have exited.
func BenchmarkPrune_10kTracked_5kAlive(b *testing.B) {
	root := b.TempDir()
	tracked := make([]uint32, 10000)
	for i := range tracked {
		pid := uint32(20000 + i)
		tracked[i] = pid
		if i%2 == 0 {
			if err := os.Mkdir(filepath.Join(root, fmt.Sprintf("%d", pid)), 0o755); err != nil {
				b.Fatal(err)
			}
		}
	}
	st := rollbuf.New()
	for _, pid := range tracked {
		st.AppendChunk(pid, []byte("x"))
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = st.PruneDead(root)
	}
}

// TestBenchDepsSanity keeps `go test ./tests/load -v` meaningful (benchmarks alone print "no tests").
func TestBenchDepsSanity(t *testing.T) {
	_, m := benchPatterns()
	if m == nil {
		t.Fatal("matcher")
	}
}
