//go:build !armprobe && !purego

package indexpanel

//go:noescape
func appendStates(out *uint32, b *int8, cols, prog *byte, count int) int

//go:noescape
func gatherStates(dst *int32, src *byte, a, b, c *uint32, pairs int, x, y, z int)

//go:noescape
func gatherStateBytes(dst *int32, src *byte, a, b, c *uint32, pairs int)

func stateAppendNative(w []uint32, b []int8, cols, prog []byte) int {
	return appendStates(&w[0], &b[0], &cols[0], &prog[0], len(cols))
}

func stateRowsNative(dst []int32, w []uint32, rows []byte, d *stateLayout) int {
	if d.fields != 3 || d.rowBits == 0 || len(dst) < 8 {
		return 0
	}
	a, b, c := &w[0], &w[2*d.base[1]], &w[2*d.base[2]]
	if d.rowBits == 24 {
		pairs := len(dst) / 8
		gatherStateBytes(&dst[0], &rows[0], a, b, c, pairs)
		return 2 * pairs
	}
	// Each pair begins at floor(2*i*rowBits/8) and consumes one
	// unaligned uint64. Leave the unpadded end to the ordinary reader.
	if len(rows) < 8 {
		return 0
	}
	pairs := min(len(dst)/8, 1+(8*(len(rows)-7)-1)/(2*d.rowBits))
	gatherStates(&dst[0], &rows[0], a, b, c, pairs, d.width[0], d.width[1], d.width[2])
	return 2 * pairs
}

//go:noescape
func appendStateTree(out *uint32, b *int8, cols, prog *byte, count int, seed uint64) int

func stateAppendSeeded(w []uint32, b []int8, cols, prog []byte, seed uint64) int {
	return appendStateTree(&w[0], &b[0], &cols[0], &prog[0], len(cols), seed)
}
