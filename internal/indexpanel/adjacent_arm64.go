//go:build !armprobe && !purego

package indexpanel

type adjacentConstants struct {
	lanes   [8]uint16
	shift   [4]int32
	high    [4]uint32
	compact [16]byte
	perm    [64][16]byte
}

// The permutation and masks are only read during conversion. There is
// no permutation lookup in the timed reduction.
var adjacentControl = func() (c adjacentConstants) {
	for i := range c.lanes {
		c.lanes[i] = uint16(i)
	}
	c.shift = [4]int32{-5, -4, -4, -4}
	c.high = [4]uint32{0xfffff800, 0xfffff000, 0xfffff000, 0xfffff000}
	c.compact = [16]byte{0, 1, 2, 4, 5, 6, 8, 9, 10, 12, 13, 14, 255, 255, 255, 255}
	for s := range 8 {
		for t := range 8 {
			if s == t {
				continue
			}
			for j, x := range adjacentOrder(s, t) {
				c.perm[s*8+t][2*j] = byte(2 * x)
				c.perm[s*8+t][2*j+1] = byte(2*x + 1)
			}
		}
	}
	return
}()

//go:noescape
func adjacentPack(dst *uint32, cols *byte, control *adjacentConstants, rows int) (ok bool)

//go:noescape
func adjacentRows(dst *int32, codes, table *uint32, rows, schedule int)

func vectorAdjacent(dst []uint32, cols []byte) bool {
	return adjacentPack(&dst[0], &cols[0], &adjacentControl, len(cols)/16)
}
