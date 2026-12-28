//go:build arm.6 && !purego && (!armprobe || bookprobe && tritprobe && code16probe && statesprobe)

package indexpanel

import "unsafe"

func (p *TritBook) nativeBook(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&b[0]))&3 != 0 || uintptr(unsafe.Pointer(&p.data[0]))&3 != 0 || uintptr(unsafe.Pointer(&w[0]))&7 != 0 {
		return false
	}
	off := p.updates * 4
	size := len(p.data) - off
	if p.dual {
		tritTableARM(&w[0], &b[0], 1)
		if p.updates > 0 {
			tritBuildDualARM(&w[0], &p.data[0], p.updates)
		}
		tritHalfARM(&dst[0], &p.data[off], &w[0], size, p.m)
	} else {
		tritTableARM(&w[0], &b[0], 0)
		if p.updates > 0 {
			tritBuildARM(&w[0], &p.data[0], p.updates)
		}
		tritSplitARM(&dst[0], &p.data[off], &w[0], size, p.m)
	}
	return true
}
