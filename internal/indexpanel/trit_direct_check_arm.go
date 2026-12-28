//go:build arm.6 && armprobe && bookprobe && tritprobe && code16probe && statesprobe && !purego && !zeroprobe

package indexpanel

import "unsafe"

// CheckTritDirectARM covers both aligned paths, including the row at which a
// short reservation becomes insufficient. The reference is the original
// no-update row packer, not the direct fallback.
func CheckTritDirectARM() bool {
	var input [3*128 + 8]int8
	var got, want [3*257 + 16]byte
	start := int(-uintptr(unsafe.Pointer(&input[0])) & 3)
	base := 4 + int(uintptr(unsafe.Pointer(&got[0]))&1)
	for t := 0; t <= 128; t++ {
		for rev := range 2 {
			a := input[start : start+384]
			clear(a)
			for j := range 128 {
				a[256*rev+j] = 1 - 2*int8((t+j)&1)
				if j < t {
					a[256*(1-rev)+(37*j+19)&127] = 1 - 2*int8((t+j/3)&1)
				}
			}
			size := 3 + 2*(128+t)
			if !tritBookBasis(want[:size], a, 3, 128, true, nil) {
				return false
			}
			for off := -2; off <= 2; off += 2 {
				for i := range got {
					got[i] = 0xa5
				}
				to := base + size + off
				if tritDirect(got[base:to], a, 3, true) != (off == 0) {
					return false
				}
				for i, v := range got {
					if i < base || i >= to {
						if v != 0xa5 {
							return false
						}
					} else if off == 0 && v != want[i-base] {
						return false
					}
				}
			}
		}
	}
	clear(input[:])
	if !tritDirect(got[base:base+3], input[start:start+384], 3, true) {
		return false
	}
	return got[base] == 128 && got[base+1] == 128 && got[base+2] == 128
}
