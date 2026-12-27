//go:build arm.6 && !purego && (!armprobe || shelfprobe)

package indexpanel

import "unsafe"

//go:noescape
func shelfHighARM(dst *int32, w *uint32, b *int8, high *uint32, tape *byte, blocks, p, a int, total *uint32)

func (p *ShelfPlan) nativeShelf(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&b[0]))&3 != 0 {
		return false
	}
	w[0], w[1] = 0, 0
	at := 1
	for _, op := range p.low {
		l := int(op >> 13 & 2047)
		colexExtendARM(&w[2*at], &w[2*(op&8191)], &b[4*(op>>24)], l)
		at += l
	}
	var tape *byte
	if p.tape != nil {
		tape = &p.tape[0]
	}
	var total [2]uint32
	if p.high[0]&shelfReverse != 0 {
		var v [4]int32
		for i := 0; i < p.p; i++ {
			for lane, x := range (*[4]int8)(b[4*i:]) {
				v[lane] += int32(x)
			}
		}
		colexWrite(total[:], 0, v)
	}
	shelfHighARM(&dst[0], &w[0], &b[0], &p.high[0], tape, p.blocks, p.p, p.a, &total[0])
	return true
}
