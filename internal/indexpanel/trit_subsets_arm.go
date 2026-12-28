//go:build arm.6 && !purego && (!armprobe || maskprobe && tritprobe && code16probe && statesprobe)

package indexpanel

import "unsafe"

func (p *TritMasks) nativeMasks(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 ||
		uintptr(unsafe.Pointer(&b[0]))&3 != 0 || uintptr(unsafe.Pointer(&p.data[0]))&3 != 0 {
		return false
	}
	if p.half {
		if uintptr(unsafe.Pointer(&dst[0]))&7 != 0 {
			return false
		}
		tritMaskHalfARM(&dst[0], &p.data[0], &b[0], &w[0], len(p.data)/32)
		return true
	}
	tritMaskBuildARM(&w[0], &b[0])
	tritMaskScanARM(&dst[0], &p.data[0], &w[0], len(p.data)/32)
	return true
}
