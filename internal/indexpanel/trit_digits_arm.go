//go:build arm.6 && !purego && (!armprobe || digit3probe && tritprobe && code16probe && statesprobe)

package indexpanel

import "unsafe"

// The assembly functions consume the complete plan and rebuild the right
// table, one pass at a time. No hidden table or row padding is required.
//
//go:noescape
func tritDigitDelta2ARM(dst *int32, a *byte, table *uint32, b *int8, m int)

//go:noescape
func tritDigitDelta4ARM(dst *int32, a *byte, table *uint32, b *int8, m int)

//go:noescape
func tritDigitTri2ARM(dst *int32, a *byte, table *uint32, b *int8, m int)

//go:noescape
func tritDigitTri4ARM(dst *int32, a *byte, table *uint32, b *int8, m int)

func (p *TritDigits) nativeDigits(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&dst[0]))&7 != 0 || uintptr(unsafe.Pointer(&w[0]))&7 != 0 ||
		uintptr(unsafe.Pointer(&p.data[0]))&3 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 {
		return false
	}
	switch {
	case p.layout.delta && p.layout.small:
		tritDigitDelta2ARM(&dst[0], &p.data[0], &w[0], &b[0], p.m)
	case p.layout.delta:
		tritDigitDelta4ARM(&dst[0], &p.data[0], &w[0], &b[0], p.m)
	case p.layout.small:
		tritDigitTri2ARM(&dst[0], &p.data[0], &w[0], &b[0], p.m)
	default:
		tritDigitTri4ARM(&dst[0], &p.data[0], &w[0], &b[0], p.m)
	}
	return true
}
