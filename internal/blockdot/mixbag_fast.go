//go:build !purego && ((chainbench && arm64) || (armprobe && arm && arm.6))

package blockdot

import "unsafe"

//go:noescape
func mixBag4(b *int8, dst *int32, positions *uint16, values *int8, header *uint32, rows *uint16, groups, blank int, runs *uint16)

func (p *MixBag4) Mul4(dst []int32, b []int8, w []uint32) error {
	if !(*Bag4)(p).valid(dst, b) {
		return ErrShape
	}
	if !modalFastOK(b) {
		return p.MulGo4(dst, b, w)
	}
	mixBag4(&b[0], &dst[0], unsafe.SliceData(p.positions), unsafe.SliceData(p.values), unsafe.SliceData(p.header), &p.rows[0], len(p.header), p.blank, unsafe.SliceData(p.runs))
	return nil
}
