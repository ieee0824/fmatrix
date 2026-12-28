//go:build arm.6 && !purego

package tritdenseone

import "unsafe"

//go:noescape
func buildARM(w *uint32, b *int8)

//go:noescape
func scanARM(a *int8, w *uint32, dst *int32, m int)

func native(p *Plan, dst []int32, b []int8, w []uint32) bool {
	// Only the private packed matrix needs word-aligned loads.
	if uintptr(unsafe.Pointer(&p.data[0]))&3 != 0 {
		return false
	}
	buildARM(&w[0], &b[0])
	scanARM(&p.data[0], &w[0], &dst[0], p.m)
	return true
}
