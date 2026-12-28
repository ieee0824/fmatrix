//go:build arm.6 && !purego && (!armprobe || fiveprobe && tritprobe && code16probe && statesprobe)

package indexpanel

import "unsafe"

// The checked packer is the only producer. All four arrays are disjoint.
// The left and right inputs are word aligned, the table 8-byte aligned.
//
//go:noescape
func tritFiveARM(dst *int32, a *byte, b *int8, w *uint32, m, banks int)

func (p *TritFive) nativeFive(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&p.data[0]))&3 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 ||
		uintptr(unsafe.Pointer(&w[0]))&7 != 0 {
		return false
	}
	tritFiveARM(&dst[0], &p.data[0], &b[0], &w[0], p.m, p.banks)
	return true
}
