//go:build !purego

package residual

import "math/bits"

//go:noescape
func changed16(x, y *float32, n, adjacent int) (skip int, mask uint64)

func (s *side) diffBlocks(x, y []float32, start int, limit int64) (int, bool) {
	n := len(x) &^ 15
	j := 0
	for j < n {
		skip, mask := changed16(&x[j], &y[j], n-j, start)
		j += skip
		if mask == 0 {
			break
		}
		for mask != 0 {
			b := bits.TrailingZeros64(mask)
			u := j + (b >> 2)
			if !s.change(u+start, x[u], y[u], limit) {
				return j, false
			}
			mask &^= uint64(15) << b
		}
		j += 16
	}
	return j, true
}

//go:noescape
func add16(dst, src *float32, n int, x float32)

//go:noescape
func madd16(dst, base, src *float32, n int, x float32)

func vectorShift(dst, src []float32, x float32) int {
	n := len(src) &^ 15
	if n > 0 {
		add16(&dst[0], &src[0], n, x)
	}
	return n
}

func vectorUpdate(dst, base, src []float32, x float32) int {
	n := len(src) &^ 15
	if n > 0 {
		madd16(&dst[0], &base[0], &src[0], n, x)
	}
	return n
}

//go:noescape
func interval16(dst, base *float32, rank *uint32, n int, lo, width uint32, inside, outside float32)

func vectorInterval(dst, base []float32, rank []uint32, lo, width uint32, inside, outside float32) int {
	n := len(rank) &^ 15
	if n > 0 {
		interval16(&dst[0], &base[0], &rank[0], n, lo, width, inside, outside)
	}
	return n
}

//go:noescape
func rowMasks(dst *uint64, x, y *float32, n, repeat int)

func (s *centerScan) blocks(x, ref []float32, c float32) (int, bool) {
	n := len(x) &^ 63
	j := 0
	var buf [32]uint64
	for j < n {
		y, repeat := &c, 1
		if ref != nil {
			y, repeat = &ref[j], 0
		}
		width := min(len(buf)*64, n-j)
		rowMasks(&buf[0], &x[j], y, width, repeat)
		for _, word := range buf[:width/64] {
			for mask := ^word; mask != 0; mask &= mask - 1 {
				index := j + bits.TrailingZeros64(mask)
				v := c
				if ref != nil {
					v = ref[index]
				}
				if !s.change(index, x[index], v) {
					return j, false
				}
			}
			j += 64
		}
	}
	return j, true
}
