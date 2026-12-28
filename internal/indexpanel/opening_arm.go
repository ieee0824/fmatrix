//go:build arm.6 && armprobe && openingprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func openARM(dst *int32, src *int8, table *uint32, keep *byte, m, width int) uint32

//go:noescape
func openSparseARM(dst *int32, src, b *int8, m int) uint32

func (p *Opening) nativeOpening(dst []int32, b []int8, w []uint32, width int) (uint32, bool) {
	if (uintptr(unsafe.Pointer(&p.src[0]))|uintptr(unsafe.Pointer(&b[0])))&3 != 0 {
		return 0, false
	}
	if p.mode == StreamSparse {
		return openSparseARM(&dst[0], &p.src[0], &b[0], p.m), true
	}
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 {
		return 0, false
	}
	twinAllARM(&w[0], &b[0], width, 128/width)
	var keep *byte
	if p.mode == Keep4 {
		keep = &p.rows[0]
	}
	return openARM(&dst[0], &p.src[0], &w[0], keep, p.m, width), true
}
