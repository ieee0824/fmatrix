//go:build arm.6 && armprobe && paintprobe && zerofastprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func paintZero16ARM(dst *int32, rows *byte, w *uint32, m int)

//go:noescape
func paintZero12ARM(dst *int32, rows *byte, w *uint32, m, left, right, degree int, lookup *byte)

func (p *PaintPlan) nativePaintZero(dst []int32, b []int8, w []uint32) bool {
	// The two LDRDs read whole dictionary words. The output uses
	// word stores, and the selectors and lookup need no alignment.
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&dst[0]))&3 != 0 {
		return false
	}
	p.buildPaint(b, w)
	if p.compact {
		paintZero12ARM(&dst[0], &p.rows[0], &w[0], p.m, p.left, p.right, p.degree, unsafe.SliceData(p.lookup))
	} else {
		paintZero16ARM(&dst[0], &p.rows[0], &w[0], p.m)
	}
	return true
}
