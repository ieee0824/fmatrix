//go:build armprobe && arm.6 && !purego

package blockdot

import "unsafe"

//go:noescape
func cursorRegMul4(b *int8, dst *int32, size, positions, indices *uint16, headers, work *uint32, d, groups int)

func (p *Cursor4) MulReg4(dst []int32, b []int8, w []uint32) error {
	if p == nil || !p.table.valid(dst, b, w) {
		return ErrShape
	}
	if !modalFastOK(b) {
		return p.MulGo4(dst, b, w)
	}
	q := &p.table
	cursorRegMul4(&b[0], &dst[0], unsafe.SliceData(q.size), unsafe.SliceData(q.positions), unsafe.SliceData(q.refs), &q.headers[0], unsafe.SliceData(w), len(q.size), len(q.headers))
	return nil
}
