package tritdense

import "math"

// MulRows is the zero-conversion control. Both signed operands stay in
// row-major order. No padding, transpose or work buffers are required.
// The caller passes three non-overlapping buffers with their exact sizes.
func MulRows(dst []int32, a, b []int8, m, k, n int) error {
	if (n != 1 && n != 2) || k < 1 || k > MaxInner || m < 1 || m > math.MaxInt/(4*n) || m > math.MaxInt/k ||
		len(a) != m*k || len(b) != k*n || len(dst) != m*n {
		return ErrShape
	}
	h := 0
	if k >= 32 && m >= 4 && rowsNative(dst, a, b, m, k, n) {
		h = k &^ 31
		if h == k {
			return nil
		}
	}
	for i := range m {
		x, y := int32(0), int32(0)
		row := a[i*k:][:k]
		for t := h; t < k; t++ {
			x += int32(row[t]) * int32(b[t*n])
			if n == 2 {
				y += int32(row[t]) * int32(b[t*n+1])
			}
		}
		d := dst[i*n:][:n]
		if h != 0 {
			x += d[0]
			if n == 2 {
				y += d[1]
			}
		}
		d[0] = x
		if n == 2 {
			d[1] = y
		}
	}
	return nil
}
