package main

import (
	"encoding/binary"
	"fmt"

	"github.com/cilium/ebpf"

	"spectral-mesh/internal/policy"
)

// syncBlockBPF loads block patterns into the kernel and toggles block_enabled.
func syncBlockBPF(objs *SpectralObjects, bpfBlocking bool, doc *policy.Document) error {
	k0 := uint32(0)
	if !bpfBlocking || doc == nil {
		z := uint32(0)
		return objs.BlockEnabled.Update(k0, &z, ebpf.UpdateAny)
	}

	rules := policy.BlockRulesForBPF(doc, policy.MaxBlockPatternsInBPF)
	if len(rules) == 0 {
		z := uint32(0)
		if err := objs.BlockEnabled.Update(k0, &z, ebpf.UpdateAny); err != nil {
			return err
		}
		return clearBlockPatterns(objs)
	}

	vs := int(objs.BlockPatterns.ValueSize())
	for i := 0; i < policy.MaxBlockPatternsInBPF; i++ {
		val := make([]byte, vs)
		if i < len(rules) {
			p := rules[i].Pattern
			if len(p) > policy.MaxBlockPatternBytes {
				return fmt.Errorf("block pattern longer than %d", policy.MaxBlockPatternBytes)
			}
			copy(val, p)
			binary.LittleEndian.PutUint32(val[64:68], uint32(len(p)))
		}
		key := uint32(i)
		if err := objs.BlockPatterns.Update(key, val, ebpf.UpdateAny); err != nil {
			return fmt.Errorf("block_patterns update: %w", err)
		}
	}

	one := uint32(1)
	return objs.BlockEnabled.Update(k0, &one, ebpf.UpdateAny)
}

func clearBlockPatterns(objs *SpectralObjects) error {
	vs := int(objs.BlockPatterns.ValueSize())
	val := make([]byte, vs)
	for i := 0; i < policy.MaxBlockPatternsInBPF; i++ {
		key := uint32(i)
		if err := objs.BlockPatterns.Update(key, val, ebpf.UpdateAny); err != nil {
			return err
		}
	}
	return nil
}
