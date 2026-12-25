//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6))

package blockdot

import "unsafe"

//go:noescape
func flexRows4(b *int8, dst *int32, col *uint16, val *int8, desc *uint32, rows, segments int, spans, quads *uint32)

func (p *FlexSpan4) Mul4(dst []int32, b []int8, w []uint32) error {
	if !p.valid(dst, b) {
		return ErrShape
	}
	if !modalFastOK(b) {
		return p.MulGo4(dst, b, w)
	}
	flexRows4(&b[0], &dst[0], unsafe.SliceData(p.cols), unsafe.SliceData(p.vals), &p.desc[0],
		p.m, len(p.desc)/p.m, unsafe.SliceData(p.spans), unsafe.SliceData(p.quads))
	return nil
}
