package tritspan

// MulStream computes the row-major product of this Plan and the unmodified
// row-major right b. It needs no workspace. n is 1 or 2, and k must be a
// multiple of 128 in [128, 65408]. rows selects either a 16-row reader or
// a 48-row reader with 32- and 16-row remainders. Both use the same Plan.
// dst and b must be disjoint.
func (p *Plan) MulStream(dst []int32, b []int8, n, rows int) error {
	if p == nil || p.m < 1 || p.k < 128 || p.k > 65408 || p.k%128 != 0 ||
		(n != 1 && n != 2) || (rows != 16 && rows != 48) ||
		len(dst) != p.m*n || len(b) != p.k*n {
		return ErrShape
	}
	if !streamNative(dst, p.data, b, p.m, p.k, n, rows) {
		streamGo(dst, p.data, b, p.m, p.k, n, rows)
	}
	return nil
}

// The independent strips read each right element at the same reduction
// position. Their left bases differ by 16*k/4 bytes.
func streamGo(dst []int32, left, b []int8, m, k, n, rows int) {
	for m >= 8 {
		h := min(m, rows) &^ 15
		if h == 0 {
			h = 8
		}
		width := min(h, 16)
		var sums [48][2]int32
		for t := range k {
			y := b[t*n : (t+1)*n]
			for i := 0; i < h; i += width {
				base := i*k/4 + (t>>3)*(2*width) + t%8
				for j := range width / 4 {
					r := i + 8*(j/2) + j%2
					x := int32(left[base+8*j])
					for c, v := range y {
						sums[r][c] += ((x + 32) >> 6) * int32(v)
						sums[r+2][c] += ((x + 8) >> 4) * int32(v)
						sums[r+4][c] += ((x + 2) >> 2) * int32(v)
						sums[r+6][c] += x * int32(v)
					}
				}
			}
		}
		for i := range h {
			for j := range n {
				v := sums[i][j]
				if i%8 >= 2 {
					v -= 4 * sums[i-2][j]
				}
				dst[i*n+j] = v
			}
		}
		left, dst, m = left[h*k/4:], dst[h*n:], m-h
	}
	for m > 0 {
		h := min(m, 2)
		var sums [2][2]int32
		for t := range k {
			y := b[t*n : (t+1)*n]
			for r := range h {
				x := left[(t>>5)*(8*h)+8*r+t%8] << (uint(t>>3&3) * 2)
				for c, v := range y {
					sums[r][c] += int32(x>>6) * int32(v)
				}
			}
		}
		for r := range h {
			copy(dst[r*n:(r+1)*n], sums[r][:n])
		}
		left, dst, m = left[h*k/4:], dst[h*n:], m-h
	}
}
