//go:build arm.6 && armprobe && joinprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func joinRows(dst *int32, data *byte, w *uint32, blocks, variant int, auxiliary *byte)

func (p *JoinedHoles) scan(dst []int32, w []uint32) int {
	block := 32
	if p.layout == Join18 {
		block = 16
	}
	if p.h.m < block || uintptr(unsafe.Pointer(&p.h.data[0]))&3 != 0 {
		return 0
	}
	n := p.h.m / block
	joinRows(&dst[0], &p.h.data[0], &w[0], n, int(p.layout), &joinedStarts[0])
	return n * block
}
