//go:build linux

package main

import "testing"

// TestSpectralEmbeddedCollectionSpec checks that the bpf2go-embedded BPF ELF parses for
// this GOARCH without loading into the kernel (no CAP_BPF required). CI runs this on
// linux/amd64 and linux/arm64 after go generate.
func TestSpectralEmbeddedCollectionSpec(t *testing.T) {
	t.Parallel()
	spec, err := LoadSpectral()
	if err != nil {
		t.Fatalf("LoadSpectral: %v", err)
	}
	if spec == nil {
		t.Fatal("nil spec")
	}
	if len(spec.Programs) == 0 {
		t.Fatal("no programs in embedded BPF")
	}
	if spec.Programs["probe_ssl_write"] == nil {
		t.Fatal("missing probe_ssl_write program")
	}
}
