//go:build arm64 && !purego && (!armprobe || paintprobe)

package indexpanel

//go:noescape
func pocketRowsAsm(dst *int32, code, side *byte, left, right, last *int8, blocks, width int)

func (p *PocketPlan) pocketNative(dst []int32, b []int8) int {
	blocks := p.m / 4
	if blocks == 0 {
		return 0
	}
	// The bias points at the last right column, even for zero colors.
	pocketRowsAsm(&dst[0], &p.code[0], &p.side[0], &b[0], &b[4*p.left], &b[4*(p.left+p.right-1)], blocks, p.left)
	return 4 * blocks
}
