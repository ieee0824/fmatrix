//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6))

package blockdot

import "unsafe"

//go:noescape
func jointRows4(b *int8, dst *int32, col *uint16, val *int8, headers *uint32, rows, segments int, spans, quads *uint32)

func (p *Joint4) Mul4(dst []int32, b []int8, w []uint32) error {
	if !p.valid(dst, b) {
		return ErrShape
	}
	if !modalFastOK(b) {
		return p.MulGo4(dst, b, w)
	}
	jointRows4(&b[0], &dst[0], unsafe.SliceData(p.col), unsafe.SliceData(p.val), &p.headers[0],
		p.m, len(p.headers)/p.m, unsafe.SliceData(p.spans), unsafe.SliceData(p.quads))
	return nil
}
