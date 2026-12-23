package worddot

// Mul rebuilds one panel of right partial sums at a time. Each
// extraction uses a bound on the original digits, even if computing
// an individual digit takes several positive and negative mask terms.
func (s *Masks) Mul(dst []int32, x []int8, n int, work []uint32) error {
	if s == nil || !valid(len(dst), s.m, n) || !valid(len(x), s.k, n) {
		return ErrShape
	}
	if len(work) < s.WorkLen() {
		return ErrLayout
	}
	work = work[:s.WorkLen()]
	s.mulFrom(dst, x, n, 0, work)
	return nil
}

func (s *Masks) mulFrom(dst []int32, x []int8, n, from int, work []uint32) {
	for j := from; j < n; j += 2 {
		columns := min(2, n-j)
		var at, part int
		ends := s.ends
		for start := 0; start < s.k; start += s.span {
			end := min(start+s.span, s.k)
			if s.group == 1 {
				if columns == 2 {
					for h := range end - start {
						i := (start+h)*n + j
						work[h] = pair(x[i], x[i+1])
					}
				} else {
					for h := range end - start {
						work[h] = uint32(x[(start+h)*n+j])
					}
				}
			} else if s.group == 4 && (end-start+3)/4%2 != 0 {
				// makeTables normally emits two four-position tables.
				// The last block may have space for just one.
				stop := start + (end-start)/8*8
				makeTables(work, x, n, j, start, stop, columns, 4)
				var v [4]uint32
				for h := range end - stop {
					i := (stop+h)*n + j
					v[h] = uint32(x[i])
					if columns == 2 {
						v[h] += uint32(x[i+1]) << 16
					}
				}
				build4(work[(stop-start)*4:], v[0], v[1], v[2], v[3])
			} else {
				makeTables(work, x, n, j, start, end, columns, s.group)
			}
			for i, last := range ends[:s.m] {
				var a, b int32
				for ; part < int(last); part++ {
					cut := s.cuts[part]
					next := at + int(cut&65535)
					sum := maskSum(s.items[at:next], work, s.w)
					at = next
					if columns == 1 {
						a += int32(sum)
						continue
					}
					bias := cut >> 16
					sum += bias + (bias << 16)
					a += int32(sum&65535) - int32(bias)
					b += int32(sum>>16) - int32(bias)
				}
				d := i*n + j
				if start != 0 {
					a += dst[d]
				}
				dst[d] = a
				if columns == 2 {
					if start != 0 {
						b += dst[d+1]
					}
					dst[d+1] = b
				}
			}
			ends = ends[s.m:]
		}
	}
}

func maskTerm(table []uint32, v uint16) uint32 {
	return uint32(int16(v)>>12) * table[v&4095]
}

func maskSum(items []uint16, table []uint32, w int) uint32 {
	var sum uint32
	if w == 1 {
		// Every nonzero is -1, so negate once after the reductions.
		for len(items) >= 4 {
			sum += table[items[0]&4095] + table[items[1]&4095] + table[items[2]&4095] + table[items[3]&4095]
			items = items[4:]
		}
		for _, v := range items {
			sum += table[v&4095]
		}
		return -sum
	}
	for len(items) >= 4 {
		sum += maskTerm(table, items[0]) + maskTerm(table, items[1]) + maskTerm(table, items[2]) + maskTerm(table, items[3])
		items = items[4:]
	}
	for _, v := range items {
		sum += maskTerm(table, v)
	}
	return sum
}
