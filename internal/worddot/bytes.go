package worddot

// Bytes is a direct two-column dot control for prevalidated inputs.
// It needs no transposed copy and reads a left byte once per pair.
// For a single column both operands are contiguous.
func Bytes(dst []int32, a, x []int8, m, k, n int) {
	if n == 1 {
		for i := range m {
			row := a[i*k : i*k+k]
			var s int32
			for t, v := range row {
				s += int32(v) * int32(x[t])
			}
			dst[i] = s
		}
		return
	}
	for i := range m {
		row := a[i*k : i*k+k]
		d := dst[i*n : i*n+n]
		j := 0
		for ; j < n-1; j += 2 {
			var s, t int32
			at := j
			for _, v := range row {
				s += int32(v) * int32(x[at])
				t += int32(v) * int32(x[at+1])
				at += n
			}
			d[j], d[j+1] = s, t
		}
		if j < n {
			var s int32
			for t, v := range row {
				s += int32(v) * int32(x[t*n+j])
			}
			d[j] = s
		}
	}
}

// BytePairs isolates the effect of packing right column pairs without
// bit planes. The fixture must satisfy Pack's signed-width and shape
// checks. Need min(k,PanelLen(w)) workspace words.
func BytePairs(dst []int32, a, x []int8, m, k, n, w int, work []uint32, unroll bool) {
	q := PanelLen(w)
	if q == 0 {
		panic(ErrWidth)
	}
	for j := 0; j < n; j += 2 {
		for b := 0; b < k; b += q {
			size := min(q, k-b)
			z := work[:size]
			if j+1 < n {
				for t := range z {
					h := (t+b)*n + j
					z[t] = pair(x[h], x[h+1])
				}
			} else {
				for t := range z {
					z[t] = uint32(x[(b+t)*n+j])
				}
			}
			for i := range m {
				row := a[i*k+b : i*k+b+size]
				var p uint32
				if unroll {
					p = wordDot(row, z)
				} else {
					for t, v := range row {
						p += uint32(v) * z[t]
					}
				}
				at := i*n + j
				if j+1 < n {
					u, v := split(p)
					if b > 0 {
						u += dst[at]
						v += dst[at+1]
					}
					dst[at], dst[at+1] = u, v
				} else {
					u := int32(p)
					if b > 0 {
						u += dst[at]
					}
					dst[at] = u
				}
			}
		}
	}
}
