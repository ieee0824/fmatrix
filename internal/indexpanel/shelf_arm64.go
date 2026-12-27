//go:build !purego && !armprobe

package indexpanel

//go:noescape
func shelfARM64(dst *int32, b *int8, w, low, high *uint32, tape *byte, nl, blocks, p, a int)

func (p *ShelfPlan) nativeShelf(dst []int32, b []int8, w []uint32) bool {
	var tape *byte
	if len(p.tape) > 0 {
		tape = &p.tape[0]
	}
	shelfARM64(&dst[0], &b[0], &w[0], &p.low[0], &p.high[0], tape, len(p.low), p.blocks, p.p, p.a)
	return true
}
