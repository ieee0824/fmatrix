//go:build arm.6 && armprobe && !columns && !purego

package main

import (
	"fmatrix/internal/blockdot"
	"fmatrix/tools/armprobe/wire"
)

// The left plan and all operand pointers are fixed before recording.
// Work displacement is measured in bytes. No spare room for a raw tail.
func halfProduct(a, b []int8, want []int32, m, k, shift int, reverse bool) bool {
	if k%16 != 0 || shift < 0 || shift > 4096 || shift%32 != 0 || 8*k+shift+4 > wire.MaxWork {
		return false
	}
	reset()
	p, err := blockdot.PackChain4(a, m, k, false, false)
	if err != nil {
		return false
	}
	put(uint32(p.Bytes()))
	put(uint32(p.SparseRecords()))
	put(uint32(p.DensePairs()))
	put(uint32(p.DenseSegments()))
	put(uint32(p.MixedSegments()))
	put(uint32(p.ExtraRanges()))
	dst := region[int32](outputAddr, len(want)+1)
	words := region[uint32](workAddr+uintptr(shift), 2*k+1)
	for i := range 3 {
		mode := i
		if reverse {
			mode = 2 - i
		}
		size := (2 - mode) * k
		var test blockdot.HalfProbe4
		if !test.Bind(p, b, words[:size:size], dst[:len(want):len(want)], mode) {
			return false
		}
		for i := range words[:size+1] {
			words[i] = 0x52d712cd
		}
		put(uint32(mode))
		put(uint32(size * 4))
		base := allocated()
		for phase := range 2 {
			for i, v := range want {
				dst[i] = ^v
			}
			dst[len(want)] = 0x6ab76ab7
			start()
			test.Run(phase == 0)
			end()
			if allocated() != base || words[size] != 0x52d712cd || dst[len(want)] != 0x6ab76ab7 {
				return false
			}
			for i, x := range want {
				if dst[i] != x {
					put(uint32(i + 1))
					put(uint32(dst[i]))
					put(uint32(x))
					return false
				}
			}
			put(0)
		}
	}
	return true
}
