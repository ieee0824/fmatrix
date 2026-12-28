//go:build arm.6 && armprobe && braidprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func braid32ARM(dst *int32, src, b *int8, tmp *uint32, m, mode int) uint32

//go:noescape
func braidBuildARM(tmp *uint32, b *int8, width, blocks int)

//go:noescape
func braidScanARM(dst *int32, src *int8, tmp *uint32, m, mode int) uint32

func (p *Braid) nativeBraid(dst []int32, b []int8, w []uint32) (uint32, bool) {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || (uintptr(unsafe.Pointer(&p.a[0]))|uintptr(unsafe.Pointer(&b[0])))&3 != 0 {
		return 0, false
	}
	if p.mode <= BraidCarry32 {
		return braid32ARM(&dst[0], &p.a[0], &b[0], &w[0], p.m, int(p.mode)), true
	}
	l := p.layout
	braidBuildARM(&w[0], &b[0], l.w1, l.n1)
	if l.n2 > 0 {
		braidBuildARM(&w[8*l.n1<<l.w1], &b[16*l.w1*l.n1], l.w2, l.n2)
	}
	return braidScanARM(&dst[0], &p.a[0], &w[0], p.m, int(p.mode)), true
}
