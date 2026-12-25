//go:build chainbench && !purego

package blockdot

// Each 16-byte table transposes four B rows and groups the two chosen
// pairs. Row and column offsets are bytes because each row has width 4.
var cellMasks = [3][16]byte{
	{0, 8, 1, 9, 2, 10, 3, 11, 4, 12, 5, 13, 6, 14, 7, 15},
	{0, 4, 1, 5, 2, 6, 3, 7, 8, 12, 9, 13, 10, 14, 11, 15},
	{0, 12, 1, 13, 2, 14, 3, 15, 4, 8, 5, 9, 6, 10, 7, 11},
}

//go:noescape
func transposeCells4(b *int8, work *uint32, cells int, codes, masks *byte, shift uint)

func (q cellOrder) right(b []int8, w []uint32) {
	n := len(b) / 16
	if n != 0 {
		transposeCells4(&b[0], &w[0], n, &q.codes[0], &cellMasks[0][0], q.shift)
	}
	clear(w[4*n:])
	if len(b)%16 != 0 {
		b = b[n*16:]
		for i, off := range cellMasks[q.code(n)] {
			if int(off) < len(b) {
				w[4*n+i/4] |= uint32(uint8(b[off])) << (8 * (i % 4))
			}
		}
	}
}
