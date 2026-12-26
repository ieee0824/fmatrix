//go:build !armprobe && !purego

package indexpanel

//go:noescape
func jointBuildAsm(out *uint32, b *int8, prog *byte, size, h int)

//go:noescape
func jointByteAsm(dst *int32, src *byte, x, y *uint32, blocks int)

//go:noescape
func jointRingAsm(dst *int32, src *byte, x *uint32, pairs, width, q, mask int)

func jointBuildNative(work []uint32, b []int8, prog []byte, h int) bool {
	jointBuildAsm(&work[0], &b[0], &prog[0], len(prog), h)
	return true
}
func jointScanNative(dst []int32, w []uint32, rows []byte, width, offset int) int {
	if width == 16 {
		blocks := len(dst) / 16
		if blocks == 0 {
			return 0
		}
		jointByteAsm(&dst[0], &rows[0], &w[0], &w[offset*2], blocks)
		return blocks * 4
	}
	if len(dst) < 8 || len(rows) < 8 {
		return 0
	}
	pairs := min(len(dst)/8, 1+(8*(len(rows)-7)-1)/(2*width))
	q := (width + 1) / 2
	jointRingAsm(&dst[0], &rows[0], &w[0], pairs, width, q, (1<<q)-1)
	return pairs * 2
}
