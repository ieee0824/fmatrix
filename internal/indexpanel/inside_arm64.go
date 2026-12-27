//go:build !armprobe && !purego

package indexpanel

//go:noescape
func insideCrossARM64(dst *int32, left, right *uint32, m, n int)

//go:noescape
func insideLinesARM64(w *uint32, b *int8, data *byte, base uint64, n int) int

//go:noescape
func insidePatchARM64(dst *int32, b *int8, data *byte, n int)

func insideNativeCross(dst []int32, left, right []uint32) bool {
	m, n := len(left)/2, len(right)/2
	rows := m &^ 3
	if rows == 0 || n < 4 {
		return false
	}
	insideCrossARM64(&dst[0], &left[0], &right[0], rows, n)
	if rows < m {
		cartNativeCross(dst[4*rows*n:], left[2*rows:], right)
	}
	return true
}

func insideNativeLines(w []uint32, b []int8, data []byte, base uint64) int {
	return insideLinesARM64(&w[0], &b[0], &data[0], base, len(w)/2)
}
func insideNativePatch(dst []int32, b []int8, data []byte) bool {
	insidePatchARM64(&dst[0], &b[0], &data[0], len(data)/3)
	return true
}
