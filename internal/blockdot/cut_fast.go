//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6))

package blockdot

import "unsafe"

//go:noescape
func cutMul4(b *int8, dst *int32, size, positions, refs *uint16, headers, work *uint32, d, groups int)

// Mul4 makes each four-lane partial sum once. The scratch layout is
// internal: A32 stores lanes 0,2,1,3 and AArch64 uses natural order.
func (p *Cut4) Mul4(dst []int32, b []int8, w []uint32) error {
	if !p.valid(dst, b, w) {
		return ErrShape
	}
	if !modalFastOK(b) {
		return p.MulGo4(dst, b, w)
	}
	cutMul4(&b[0], &dst[0], unsafe.SliceData(p.size), unsafe.SliceData(p.positions), unsafe.SliceData(p.refs),
		&p.headers[0], unsafe.SliceData(w), len(p.size), len(p.headers))
	return nil
}
