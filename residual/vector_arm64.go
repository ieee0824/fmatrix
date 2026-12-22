//go:build !purego

package residual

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
