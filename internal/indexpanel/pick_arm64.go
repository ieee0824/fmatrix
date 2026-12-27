//go:build arm64 && !purego && (!armprobe || paintprobe)

package indexpanel

//go:noescape
func pickRowsAsm(dst *int32, code *byte, left, right, colour *int8, blocks, lb, rb int)

func (p *PickPlan) pickNative(dst []int32, b []int8) int {
	blocks := p.m / 4
	if blocks == 0 {
		return 0
	}
	if p.left == 0 {
		// Eight is not a possible left width for a packed row.
		pickRowsAsm(&dst[0], &p.code[0], &b[0], &b[0], &b[0], blocks, 8, 8)
	} else {
		// The colour base is one column before the first colour. Even
		// if there are no colours, that is the last right column.
		pickRowsAsm(&dst[0], &p.code[0], &b[0], &b[4*p.left], &b[4*(p.left+p.right-1)],
			blocks, int(p.lbits), int(p.rbits))
	}
	return 4 * blocks
}
