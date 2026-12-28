//go:build arm.6 && !purego && (!armprobe || escapeprobe && tritprobe && code16probe && statesprobe)

package indexpanel

import "unsafe"

// tritEscapeARM reads a validated stream: high-end tags, IDs and short
// distances, and seven low-end words for each dense exception.
// dst and src are word aligned, and table is doubleword aligned.
//
//go:noescape
func tritEscapeARM(dst *int32, src *byte, table *uint32, size, m int)

func (p *TritEscape) nativeEscape(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 ||
		uintptr(unsafe.Pointer(&b[0]))&3 != 0 || uintptr(unsafe.Pointer(&p.data[0]))&3 != 0 {
		return false
	}
	tritTableARM(&w[0], &b[0], 1)
	tritEscapeARM(&dst[0], &p.data[0], &w[0], len(p.data), p.m)
	return true
}
