//go:build arm.6 && !purego && (!armprobe || (colexprobe && pascalprobe))

package indexpanel

import "unsafe"

//go:noescape
func pascalBuildARM(w *uint32, b *int8, low *uint16, n, seeds, start int, adj *uint32)

//go:noescape
func pascalReverseARM(adj *uint32, b *int8, rows *byte, n int)

//go:noescape
func pascalOutputARM(dst *int32, b *int8, w, adj, stack, ops, first *uint32, n int)

func (p *PascalPlan) nativePascal(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&b[0]))&3 != 0 {
		return false
	}
	var adj, stack, mask *uint32
	if p.first == nil {
		adj = &w[2*p.words]
		stack = &w[2*(p.words+8+len(p.reverse))]
	} else {
		mask = &p.first[0]
	}
	pascalBuildARM(&w[0], &b[0], unsafe.SliceData(p.low), len(p.low), p.seeds, p.words-p.seeds, adj)
	if len(p.reverse) != 0 {
		pascalReverseARM(adj, &b[0], &p.reverse[0], len(p.reverse))
	}
	pascalOutputARM(&dst[0], &b[0], &w[0], adj, stack, &p.high[0], mask, len(p.high))
	return true
}
