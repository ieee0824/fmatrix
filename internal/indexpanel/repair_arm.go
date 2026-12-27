//go:build arm.6 && armprobe && repairprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func correctSwaps(dst *int32, b *int8, patch *uint32, count int)

//go:noescape
func scatter16(dst *int32, b *int8, positions *byte, rows *uint32, count int)

func (p *Repaired) correctNative(dst []int32, b []int8) bool {
	if uintptr(unsafe.Pointer(&b[0]))&3 != 0 || (len(p.rows) > 0 && p.degree != 16) {
		return false
	}
	if len(p.patch) > 0 {
		correctSwaps(&dst[0], &b[0], &p.patch[0], len(p.patch))
	}
	if len(p.rows) > 0 {
		scatter16(&dst[0], &b[0], &p.raw[0], &p.rows[0], len(p.rows))
	}
	return true
}

//go:noescape
func correctResiduals(dst *int32, w *uint32, patch *uint32, count int)

func addResidualNative(dst []int32, w, patch []uint32) bool {
	correctResiduals(&dst[0], &w[0], &patch[0], len(patch))
	return true
}
