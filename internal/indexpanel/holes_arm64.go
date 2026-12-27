//go:build !armprobe && !purego

package indexpanel

//go:noescape
func holeTable(dst *uint32, keys *uint16, delta *uint64, n int, seed uint64)

//go:noescape
func holeLanes(dst *int32, data *byte, work *uint32, pairs, second, stride int)

//go:noescape
func holeDigits(dst *int32, data *byte, work *uint32, rows, second, stride int, correction int64)

func holeTableNative(dst []uint32, keys []uint16, d *[32]uint64, seed uint64) bool {
	holeTable(&dst[0], &keys[0], &d[0], len(keys), seed)
	return true
}
func (p *Holes) holeNative(dst []int32, w []uint32, correction int64) int {
	n := p.m
	if p.stride == 3 {
		n--
	} // 4- or 8-byte loads always end inside the slice.
	if p.six {
		if n > 0 {
			holeDigits(&dst[0], &p.data[0], &w[0], n, p.second, p.stride, correction)
		}
		return n
	}
	if n > 1 {
		holeLanes(&dst[0], &p.data[0], &w[0], n/2, p.second, p.stride)
	}
	return n &^ 1
}
