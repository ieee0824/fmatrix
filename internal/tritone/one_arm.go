//go:build arm.6 && !purego

package tritone

import "unsafe"

// The assembly loads B a signed byte at a time. The general reader loads
// packed trits with LDMIA, so check that one internal pointer as well.

//go:noescape
func buildTritsARM(w *uint32, b *int8)

//go:noescape
func buildSignsARM(w *uint32, b *int8) int32

//go:noescape
func scanTritsARM(dst *int32, a *byte, w *uint32, m int)

//go:noescape
func scanSignsARM(dst *int32, a *byte, w *uint32, m int, total int32)

func native(p *Plan, dst []int32, b []int8, w []uint32) bool {
	if p.signs {
		total := buildSignsARM(&w[0], &b[0])
		scanSignsARM(&dst[0], &p.data[0], &w[0], len(dst), total)
	} else {
		if uintptr(unsafe.Pointer(&p.data[0]))&3 != 0 {
			return false
		}
		buildTritsARM(&w[0], &b[0])
		scanTritsARM(&dst[0], &p.data[0], &w[0], len(dst))
	}
	return true
}
