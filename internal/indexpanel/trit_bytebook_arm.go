//go:build arm.6 && !purego && (!armprobe || bytebookprobe && bookprobe && tritprobe && code16probe && statesprobe)

package indexpanel

import "unsafe"

// Mode bit 0 selects the plain table, bit 1 adds the upper bank. The
// validated left is word aligned and w is 8-byte aligned.
//
//go:noescape
func tritByteBookARM(dst *int32, src *byte, w *uint32, size, m, mode int)

func (p *TritByteBook) nativeByteBook(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&b[0]))&3 != 0 || uintptr(unsafe.Pointer(&p.data[0]))&3 != 0 || uintptr(unsafe.Pointer(&w[0]))&7 != 0 {
		return false
	}
	mode := 0
	if p.dual {
		tritTableARM(&w[0], &b[0], 1)
		if p.updates != 0 {
			tritBuildDualARM(&w[0], &p.data[0], p.updates)
		}
	} else {
		mode = 1
		tritTableARM(&w[0], &b[0], 0)
		if p.updates != 0 {
			tritBuildARM(&w[0], &p.data[0], p.updates)
		}
	}
	if p.wide {
		mode += 2
	}
	off := 4 * p.updates
	tritByteBookARM(&dst[0], &p.data[off], &w[0], len(p.data)-off, p.m, mode)
	return true
}
