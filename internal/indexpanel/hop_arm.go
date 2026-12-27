//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && hopprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func hopReadARM(dst *int32, rows *byte, w *uint32, m, selector int)

func (p *HopPlan) nativeHop(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 ||
		p.mode == HopAddress && uintptr(unsafe.Pointer(&p.code[0]))&1 != 0 {
		return false
	}
	n := 128 / p.width
	twinAllARM(&w[0], &b[0], p.width, n)
	if n < p.groups {
		twinAllARM(&w[(2*n)<<p.width], &b[4*n*p.width], 128-n*p.width, 1)
	}
	hopReadARM(&dst[0], &p.code[0], &w[0], p.m, 16*int(p.mode)+p.width)
	return true
}
