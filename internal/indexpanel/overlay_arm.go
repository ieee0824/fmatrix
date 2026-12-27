//go:build arm.6 && !purego && (!armprobe || overlayprobe)

package indexpanel

import "unsafe"

//go:noescape
func overlayExtendARM(dst, src *uint32, b *int8, n int, pivot *uint32)

//go:noescape
func overlayHighARM(dst *int32, w *uint32, b *int8, high, stack *uint32, blocks, p, a int, total, pivot *uint32)

func (p *OverlayPlan) nativeOverlay(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&b[0]))&3 != 0 {
		return false
	}
	base, seed, total := p.pivot(b)
	var root, diff [2]uint32
	colexWrite(root[:], 0, base)
	colexWrite(diff[:], 0, total)
	colexWrite(w, int(p.starts[0]), [4]int32{})
	level, src, at := 0, 0, 0
	for _, op := range p.low {
		if op&overlayRestart != 0 {
			src, at = int(p.starts[level]), int(p.starts[level+1])
			level++
		}
		x, c := int(op>>11&15), int(op&2047)
		overlayExtendARM(&w[2*at], &w[2*src], &b[4*x], c, &root[0])
		at += c
	}
	colexWrite(w, p.slots, seed)
	overlayHighARM(&dst[0], &w[0], &b[0], &p.high[0], &w[2*p.slots], p.blocks, p.p, p.a, &diff[0], &root[0])
	return true
}
