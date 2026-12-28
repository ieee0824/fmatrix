//go:build arm.6 && !purego

package tritfew

import "unsafe"

//go:noescape
func buildARM(w *uint32, b *int8)

//go:noescape
func scanARM(dst *int32, a *byte, w *uint32, b *int8, size, m int)

func native(p *Plan, dst []int32, b []int8, w []uint32) bool {
	var table *uint32
	if p.table {
		// Only dense records use aligned word loads. A small partial
		// record may be byte-aligned by the allocator.
		if len(p.data) >= 32 && uintptr(unsafe.Pointer(&p.data[0]))&3 != 0 {
			return false
		}
		table = &w[0]
		buildARM(table, &b[0])
	}
	scanARM(&dst[0], &p.data[0], table, &b[0], len(p.data), p.m)
	return true
}
