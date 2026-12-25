//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6))

package blockdot

import "unsafe"

//go:noescape
func scalePositions4(b *int8, dst *int32, col *uint16, sizes *uint32, m int)

//go:noescape
func scaleMasks4(b *int8, dst *int32, col *uint16, sizes *uint32, m, rule int)

func (p *Scale4) Mul4(dst []int32, b []int8, w []uint32) error {
	if !p.valid(dst, b) {
		return ErrShape
	}
	if !modalFastOK(b) {
		return p.MulGo4(dst, b, w)
	}
	if p.rule == ScalePositions {
		scalePositions4(&b[0], &dst[0], unsafe.SliceData(p.data), &p.rows[0], len(p.rows))
	} else {
		scaleMasks4(&b[0], &dst[0], unsafe.SliceData(p.data), &p.rows[0], len(p.rows), int(p.rule))
	}
	return nil
}
