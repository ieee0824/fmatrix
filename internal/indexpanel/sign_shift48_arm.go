//go:build arm.6 && !purego && (!armprobe || (shift48probe && trifoldprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe))

package indexpanel

import "unsafe"

// signShift48ARM consumes the checked sign stream.
// All pointers are word-aligned, w is doubleword-aligned. No overlap.
//
//go:noescape
func signShift48ARM(dst *int32, a *byte, b *int8, w *uint32, m int)

func (p *SignShift48) nativeShift48(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 ||
		uintptr(unsafe.Pointer(&p.data[0]))&3 != 0 || uintptr(unsafe.Pointer(&dst[0]))&3 != 0 {
		return false
	}
	signShift48ARM(&dst[0], &p.data[0], &b[0], &w[0], p.m)
	return true
}

//go:noescape
func signShift48PackARM(dst *byte, a *int8, m int) uint32

func nativeShift48Pack(dst []byte, a []int8, m int) (bool, bool) {
	if uintptr(unsafe.Pointer(&a[0]))&3 != 0 || uintptr(unsafe.Pointer(&dst[0]))&3 != 0 {
		return false, false
	}
	return true, signShift48PackARM(&dst[0], &a[0], m) == 0
}
