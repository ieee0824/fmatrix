//go:build arm.6 && !purego && (!armprobe || (bytepassesprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe))

package indexpanel

import "unsafe"

//go:noescape
func signOctetsARM(dst *int32, a *byte, b *int8, w *uint32, m, mode int)

func (p *SignOctets) nativeOctets(dst []int32, b []int8, w []uint32) bool {
	d := uintptr(unsafe.Pointer(&dst[0]))
	if d&3 != 0 || uintptr(unsafe.Pointer(&p.data[0]))&3 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 ||
		uintptr(unsafe.Pointer(&w[0]))&7 != 0 {
		return false
	}
	// At exactly 512 rows the free half has no alignment slack.
	if p.m == 512 && d&4 != 0 && p.mode != OctetFull && p.mode != OctetPairs {
		return false
	}
	signOctetsARM(&dst[0], &p.data[0], &b[0], &w[0], p.m, p.mode)
	return true
}
