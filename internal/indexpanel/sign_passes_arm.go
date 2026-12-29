//go:build arm.6 && !purego && (!armprobe || (passesprobe && signsprobe && tritprobe && code16probe && statesprobe))

package indexpanel

import "unsafe"

// signPassesARM consumes the checked pass stream corresponding to mode.
// All pointers are word-aligned, w is doubleword-aligned. No overlap.
//
//go:noescape
func signPassesARM(dst *int32, a *byte, b *int8, w *uint32, m, mode int)

func (p *SignPasses) nativePasses(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 ||
		uintptr(unsafe.Pointer(&p.data[0]))&3 != 0 || uintptr(unsafe.Pointer(&dst[0]))&3 != 0 {
		return false
	}
	signPassesARM(&dst[0], &p.data[0], &b[0], &w[0], p.m, p.mode)
	return true
}
