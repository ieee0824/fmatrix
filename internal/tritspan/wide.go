package tritspan

import "fmatrix/internal/tritright"

// WorkLen returns the number of int8 workspace elements for MulWide.
// Four columns use the original Mul4 dimensions. Six and eight columns
// accept the full 128-element panels of the single-core comparison.
func (p *Plan) WorkLen(n int) int {
	if p == nil || p.m < 1 || p.k < 32 {
		return 0
	}
	if n == 4 || (n == 6 || n == 8) && p.k%128 == 0 {
		return n * p.k
	}
	return 0
}

// MulWide computes A*B for n=4,6,8. The same two-bit left data can be
// reused at every width. B is a fresh row-major [k][n] matrix; conversion
// into work is part of this call. The three slices must be disjoint.
func (p *Plan) MulWide(dst []int32, b, work []int8, n int) error {
	size := p.WorkLen(n)
	if size == 0 || len(dst) != p.m*n || len(b) != size || len(work) < size {
		return ErrShape
	}
	if n == 4 {
		return p.Mul4(dst, b, work)
	}
	work = work[:size:size]
	if !tritright.Pack(work, b, p.k, n) {
		return ErrShape
	}
	if !wideNative(dst, p.data, work, p.m, p.k, n) {
		wideGo(dst, p.data, work, p.m, p.k, n)
	}
	return nil
}

// Match the row ordering of Pack, including the bit-field tail that
// alternates pairs of rows after the final balanced radix-4 record.
func wideGo(dst []int32, left, w []int8, m, k, n int) {
	for m >= 8 {
		h := 8
		if m >= 16 {
			h = 16
		}
		var sum [16][8]int32
		for t := 0; t < k; t += 8 {
			for j := range h / 4 {
				r := 8*(j/2) + j%2
				for u := range 8 {
					x := int32(left[8*j+u])
					for col := range n {
						y := int32(w[t*n+8*col+u])
						sum[r][col] += ((x + 32) >> 6) * y
						sum[r+2][col] += ((x + 8) >> 4) * y
						sum[r+4][col] += ((x + 2) >> 2) * y
						sum[r+6][col] += x * y
					}
				}
			}
			left = left[2*h:]
		}
		for i := 0; i < h; i++ {
			for col := range n {
				v := sum[i][col]
				if i%8 >= 2 {
					v -= 4 * sum[i-2][col]
				}
				dst[i*n+col] = v
			}
		}
		dst = dst[h*n:]
		m -= h
	}
	for m > 0 {
		h := min(m, 2)
		var sum [2][8]int32
		for t := 0; t < k; t += 32 {
			for r := range h {
				for u := range 8 {
					x := left[8*r+u]
					for q := range 4 {
						v := int32(x >> 6)
						for col := range n {
							sum[r][col] += v * int32(w[(t+8*q)*n+8*col+u])
						}
						x <<= 2
					}
				}
			}
			left = left[8*h:]
		}
		for r := range h {
			copy(dst[r*n:(r+1)*n], sum[r][:n])
		}
		dst = dst[h*n:]
		m -= h
	}
}
