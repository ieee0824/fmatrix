//go:build arm.6 && armprobe && alternatingprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func altTableARM(even, odd *uint32, b *int8, k, mode int)

//go:noescape
func altListARM(dst *int32, b *int8, src *byte, m int)

//go:noescape
func altDualARM(dst *int32, src *byte, even, odd *uint32, m int)

//go:noescape
func altSplitARM(dst *int32, src *byte, table *uint32, m int)

func (p *Alternating) nativeAlternating(dst []int32, b []int8, w []uint32, even, odd int) bool {
	if uintptr(unsafe.Pointer(&b[0]))&3 != 0 {
		return false
	}
	if p.mode == AltIndex {
		altListARM(&dst[0], &b[0], &p.data[0], p.m)
		return true
	}
	if p.k < 4 || uintptr(unsafe.Pointer(&w[0]))&7 != 0 {
		return false
	}
	lo, hi := &w[2*even], &w[2*odd]
	altTableARM(lo, hi, &b[0], p.k, int(p.mode))
	if p.mode == AltSplit {
		altSplitARM(&dst[0], &p.data[0], lo, p.m)
	} else {
		altDualARM(&dst[0], &p.data[0], lo, hi, p.m)
	}
	return true
}
