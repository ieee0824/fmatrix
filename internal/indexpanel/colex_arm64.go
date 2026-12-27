//go:build !purego && !armprobe

package indexpanel

//go:noescape
func colexTableARM64(w *uint32, b *int8, codes *uint16, n int)

//go:noescape
func colexRunsARM64(dst *int32, b *int8, w *uint32, ops *colexOp, n int)

//go:noescape
func colexTreeARM64(dst *int32, w *uint32, ops *colexOp, n int)

//go:noescape
func colexLookupARM64(dst *int32, b *int8, w *uint32, indices *uint32, m, l, q int)

//go:noescape
func colexSplitARM64(dst *int32, b *int8, w *uint32, low, high *uint32, nl, nh, l int)

func (p *ColexPlan) nativeRuns(dst []int32, b []int8, w []uint32) bool {
	var table *uint32
	if len(p.diffs) > 0 {
		table = &w[0]
		colexTableARM64(table, &b[0], &p.diffs[0], len(p.diffs))
	}
	if p.mode == ColexStar || p.mode == ColexTree {
		colexTreeARM64(&dst[0], table, &p.ops[0], len(p.ops))
	} else {
		colexRunsARM64(&dst[0], &b[0], table, &p.ops[0], len(p.ops))
	}
	return true
}
func (p *ColexPlan) nativeCross(dst []int32, b []int8, w []uint32) bool {
	if p.mode == ColexLookup {
		colexLookupARM64(&dst[0], &b[0], &w[0], &p.lookup[0], p.m, p.split, p.n-p.split)
	} else {
		colexSplitARM64(&dst[0], &b[0], &w[0], &p.low[0], &p.high[0], len(p.low), len(p.high), p.split)
	}
	return true
}
