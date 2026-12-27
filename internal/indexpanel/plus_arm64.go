//go:build arm64 && !purego && (!armprobe || paintprobe)

package indexpanel

//go:noescape
func plusRowsAsm(dst *int32, b *int8, work *uint32, code, tree, lookup *byte, m, left, n, count int, compact int)
func (p *PlusPlan) nativePlus(dst []int32, b []int8, work []uint32) bool {
	var tree, lookup *byte
	compact := 0
	if len(p.tree) > 0 {
		tree = &p.tree[0]
	}
	if len(p.lookup) > 0 {
		lookup = &p.lookup[0]
	}
	if p.compact {
		compact = 1
	}
	plusRowsAsm(&dst[0], &b[0], &work[0], &p.code[0], tree, lookup, p.m, p.left, p.left+p.right, len(p.tree)/2, compact)
	return true
}
