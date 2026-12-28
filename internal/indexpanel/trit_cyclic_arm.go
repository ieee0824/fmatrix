//go:build arm.6 && !purego && (!armprobe || walkprobe && tritprobe && code16probe && statesprobe)

package indexpanel

import "unsafe"

func (p *TritWalk) nativeWalk(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 ||
		uintptr(unsafe.Pointer(&p.data[0]))&3 != 0 || uintptr(unsafe.Pointer(&dst[0]))&7 != 0 {
		return false
	}
	tritWalkARM(&dst[0], &p.data[0], &b[0], &w[0], len(p.data)/32, p.groups)
	return true
}
