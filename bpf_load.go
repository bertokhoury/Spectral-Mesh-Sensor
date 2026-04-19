package main

import (
	"fmt"
	"os"
)

// normalizeRingbufMaxEntries returns a valid BPF ring buffer map size: power of 2, multiple of page size (kernel rules).
func normalizeRingbufMaxEntries(n uint32) (uint32, error) {
	const minBytes = 1 << 12 // 4096
	page := uint32(os.Getpagesize())
	if n == 0 {
		n = 16 * 1024 * 1024
	}
	if n < minBytes {
		n = minBytes
	}
	if n&(n-1) != 0 {
		n--
		n |= n >> 1
		n |= n >> 2
		n |= n >> 4
		n |= n >> 8
		n |= n >> 16
		n++
	}
	if n < minBytes {
		n = minBytes
	}
	if n%page != 0 {
		return 0, fmt.Errorf("ringbuf size %d must be a multiple of page size %d (use a power of two ≥ %d)", n, page, minBytes)
	}
	return n, nil
}

// loadSpectralBPF loads BPF objects with an optional ring buffer byte capacity (replaces default map max_entries).
func loadSpectralBPF(ringbufBytes uint32) (*SpectralObjects, error) {
	maxEnt, err := normalizeRingbufMaxEntries(ringbufBytes)
	if err != nil {
		return nil, err
	}
	spec, err := LoadSpectral()
	if err != nil {
		return nil, err
	}
	if m := spec.Maps["events"]; m != nil {
		m.MaxEntries = maxEnt
	}
	var objs SpectralObjects
	if err := spec.LoadAndAssign(&objs, nil); err != nil {
		return nil, err
	}
	return &objs, nil
}
