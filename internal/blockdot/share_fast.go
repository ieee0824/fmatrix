//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6))

package blockdot

import "unsafe"

//go:noescape
func shareMul4(b *int8, dst *int32, size, positions, refs, direct *uint16, headers, work *uint32, d, groups int)

func (p *Share4) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || !p.table.valid(dst, b, w) {
		return ErrShape
	}
	if !modalFastOK(b) {
		return p.MulGo4(dst, b, w)
	}
	q := &p.table
	shareMul4(&b[0], &dst[0], unsafe.SliceData(q.size), unsafe.SliceData(q.positions), unsafe.SliceData(q.refs),
		unsafe.SliceData(p.direct), &q.headers[0], unsafe.SliceData(w), len(q.size), len(q.headers))
	return nil
}
