//go:build arm64 && !purego && (!armprobe || paintprobe)

package indexpanel

import "unsafe"

//go:noescape
func paintARM64(dst *int32, b *int8, work *uint32, rows, tree, lookup *byte, m, left, right, active, treeBytes, degree int)

func (p *PaintPlan) nativePaint(dst []int32, b []int8, work []uint32) bool {
	// A zero degree describes an all-plain compact stream. Use -1
	// to select two-byte rows, which never need the neighbor table.
	degree := p.degree
	if !p.compact {
		degree = -1
	}
	paintARM64(&dst[0], &b[0], &work[0], &p.rows[0],
		unsafe.SliceData(p.tree), unsafe.SliceData(p.lookup),
		p.m, p.left, p.right, p.active, len(p.tree), degree)
	return true
}
