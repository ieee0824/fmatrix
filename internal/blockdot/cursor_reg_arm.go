//go:build armprobe && arm.6 && !purego

package blockdot

import "unsafe"

//go:noescape
func cursorRegMul4(b *int8, dst *int32, size, positions, indices *uint16, headers, work *uint32, d, groups int)

// RegisterCursor4 uses the same storage as Cursor4. Make it a concrete
// plan so the benchmark interface never copies slice arguments through
// a second Go stack frame on ARMv6.
type RegisterCursor4 Cursor4

func (p *RegisterCursor4) Bytes() int    { return p.table.Bytes() }
func (p *RegisterCursor4) WorkLen4() int { return p.table.WorkLen4() }

func (p *RegisterCursor4) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || !p.table.valid(dst, b, w) {
		return ErrShape
	}
	if !modalFastOK(b) {
		return (*Cursor4)(p).MulGo4(dst, b, w)
	}
	q := &p.table
	cursorRegMul4(&b[0], &dst[0], unsafe.SliceData(q.size), unsafe.SliceData(q.positions), unsafe.SliceData(q.refs), &q.headers[0], unsafe.SliceData(w), len(q.size), len(q.headers))
	return nil
}
