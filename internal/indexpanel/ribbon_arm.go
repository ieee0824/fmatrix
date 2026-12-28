//go:build arm.6 && armprobe && ribbonprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func ribbonRowsARM(dst *int32, src *byte, table, bias *uint32, size int)

func (p *Ribbon) ribbonNative(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 || uintptr(unsafe.Pointer(&p.data[0]))&3 != 0 {
		return false
	}
	n := 2 * int(p.data[0])
	base, bias := &w[0], &w[256+n]
	arborCenterARM(base, bias, &b[0], &p.data[1+n])
	if n != 0 {
		arborPairsARM(base, &w[256], &p.data[1], n/2)
	}
	x := p.data[p.start:]
	ribbonRowsARM(&dst[0], &x[0], base, bias, len(x))
	return true
}
