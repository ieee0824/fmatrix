package fmatrix

import "math"

// AppendBytes packs A row pairs and B column pairs for the Pi's ARMv6
// dual multiply-add path. It refuses any rounding, even a negative zero.
// The return value on failure is the unmodified input slice.
func AppendBytes(dst []byte, a, b []float32, m, k, n int) ([]byte, bool) {
	if !shape(a, m, k) || !shape(b, k, n) || m <= 0 || n <= 0 || k <= 0 || max(m, n, k) > 8192 {
		return dst, false
	}
	for _, x := range [][]float32{a, b} {
		for _, f := range x {
			if !(f >= -128 && f <= 127) || math.Float32bits(float32(int8(f))) != math.Float32bits(f) {
				return dst, false
			}
		}
	}
	for side, x := range [][]float32{a, b} {
		rows := m
		if side == 1 {
			rows = n
		}
		for i := 0; i < rows; i += 2 {
			for p := 0; p < k; p += 4 {
				for r := i; r < i+2; r++ {
					for j := p; j < p+4; j++ {
						var v byte
						if r < rows && j < k {
							idx := r*k + j
							if side == 1 {
								idx = j*n + r
							}
							v = byte(int8(x[idx]))
						}
						dst = append(dst, v)
					}
				}
			}
		}
	}
	return dst, true
}
