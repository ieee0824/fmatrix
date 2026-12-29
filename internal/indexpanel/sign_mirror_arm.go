//go:build arm.6 && !purego && (!armprobe || (signmirrorprobe && bytepassesprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe))

package indexpanel

import "unsafe"

//go:noescape
func signMirrorARM(dst *int32, a *byte, b *int8, w *uint32, m int)

func (p *SignMirror) nativeMirror(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&dst[0]))&3 != 0 || uintptr(unsafe.Pointer(&p.data[0]))&3 != 0 ||
		uintptr(unsafe.Pointer(&b[0]))&3 != 0 || uintptr(unsafe.Pointer(&w[0]))&7 != 0 {
		return false
	}
	signMirrorARM(&dst[0], &p.data[0], &b[0], &w[0], p.m)
	return true
}
