//go:build arm.6 && !purego && (!armprobe || (trifoldprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe))

package indexpanel

import "unsafe"

// signTrifoldARM consumes the checked sign stream.
// All pointers are word-aligned, w is doubleword-aligned. No overlap.
//
//go:noescape
func signTrifoldARM(dst *int32, a *byte, b *int8, w *uint32, m int)

func (p *SignTrifold) nativeTrifold(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 ||
		uintptr(unsafe.Pointer(&p.data[0]))&3 != 0 || uintptr(unsafe.Pointer(&dst[0]))&3 != 0 {
		return false
	}
	signTrifoldARM(&dst[0], &p.data[0], &b[0], &w[0], p.m)
	return true
}
