//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6))

package blockdot

import "unsafe"

//go:noescape
func bagWords4(b *int8, dst *int32, positions *uint16, values *int8, header *uint32, rows *uint16, groups, blank int)

//go:noescape
func bagRuns4(b *int8, dst *int32, positions *uint16, runs *uint16, header *uint32, rows *uint16, groups, blank int)

func (p *Bag4) Mul4(dst []int32, b []int8, w []uint32) error {
	if !p.valid(dst, b) {
		return ErrShape
	}
	if !modalFastOK(b) {
		return p.MulGo4(dst, b, w)
	}
	cols, header := unsafe.SliceData(p.positions), unsafe.SliceData(p.header)
	if len(p.runs) > 0 {
		bagRuns4(&b[0], &dst[0], cols, &p.runs[0], header, &p.rows[0], len(p.header), p.blank)
	} else {
		bagWords4(&b[0], &dst[0], cols, unsafe.SliceData(p.values), header, &p.rows[0], len(p.header), p.blank)
	}
	return nil
}
