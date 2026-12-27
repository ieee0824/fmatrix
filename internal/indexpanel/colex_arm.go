//go:build arm.6 && !purego && (!armprobe || colexprobe)

package indexpanel

import "unsafe"

//go:noescape
func colexTableARM(w *uint32, b *int8, codes *uint16, n int)

//go:noescape
func colexRunsARM(dst *int32, b *int8, w *uint32, ops *colexOp, n, scatter int)

//go:noescape
func colexExtendARM(dst, src *uint32, b *int8, n int)

//go:noescape
func colexLookupARM(dst *int32, w, ops *uint32, n int)

//go:noescape
func colexSplitARM(dst *int32, w, stack *uint32, b *int8, ops *uint32, n int)

func (p *ColexPlan) nativeRuns(dst []int32, b []int8, w []uint32) bool {
	var table *uint32
	if len(p.diffs) > 0 {
		table = &w[0]
		colexTableARM(table, &b[0], &p.diffs[0], len(p.diffs))
	}
	scatter := 0
	if p.mode == ColexStar || p.mode == ColexTree {
		scatter = 1
	}
	colexRunsARM(&dst[0], &b[0], table, &p.ops[0], len(p.ops), scatter)
	return true
}

func (p *ColexPlan) nativeCross(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&b[0]))&3 != 0 {
		return false
	}
	l, q := p.split, p.n-p.split
	if p.mode == ColexLookup {
		for _, part := range [2][3]int{{0, 0, l}, {1 << l, l, q}} {
			offset, col, width := part[0], part[1], part[2]
			w[2*offset], w[2*offset+1] = 0, 0
			for i := range width {
				colexExtendARM(&w[2*(offset+1<<i)], &w[2*offset], &b[4*(col+i)], 1<<i)
			}
		}
		colexLookupARM(&dst[0], &w[0], &p.lookup[0], p.m)
		return true
	}
	at := 1
	w[0], w[1] = 0, 0
	for _, op := range p.low {
		c := int(op >> 13 & 2047)
		colexExtendARM(&w[2*at], &w[2*(op&8191)], &b[4*(op>>24)], c)
		at += c
	}
	w[2*at], w[2*at+1] = 0, 0
	colexSplitARM(&dst[0], &w[0], &w[2*at], &b[4*l], &p.high[0], len(p.high))
	return true
}
