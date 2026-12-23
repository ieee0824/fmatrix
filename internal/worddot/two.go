package worddot

// MulTwoPairs applies two independent 32-bit words to a shared mask
// stream. Both results have their own carries. Adjacent table words
// correspond to the same subset of the same four or eight positions.
func (s *Masks) MulTwoPairs(dst []int32, x []int8, n int, work []uint32) error {
	if s == nil || !valid(len(dst), s.m, n) || !valid(len(x), s.k, n) {
		return ErrShape
	}
	size := s.WorkLen()
	if len(work) < 2*size {
		return ErrLayout
	}
	work = work[:2*size]
	j := 0
	for ; j+4 <= n; j += 4 {
		var at, part int
		ends := s.ends
		for start := 0; start < s.k; start += s.span {
			end := min(start+s.span, s.k)
			fillPairs(work, x, n, j, start, end, s.group)
			for i, last := range ends[:s.m] {
				var a, b, c, d int32
				for ; part < int(last); part++ {
					cut := s.cuts[part]
					next := at + int(cut&65535)
					p, q := maskTwo(s.items[at:next], work, s.w)
					at = next
					bias := cut >> 16
					offset := bias + bias<<16
					p += offset
					q += offset
					a += int32(p&65535) - int32(bias)
					b += int32(p>>16) - int32(bias)
					c += int32(q&65535) - int32(bias)
					d += int32(q>>16) - int32(bias)
				}
				row := dst[i*n+j : i*n+j+4]
				if start > 0 {
					a += row[0]
					b += row[1]
					c += row[2]
					d += row[3]
				}
				row[0], row[1], row[2], row[3] = a, b, c, d
			}
			ends = ends[s.m:]
		}
	}
	if j < n {
		s.mulFrom(dst, x, n, j, work[:size])
	}
	return nil
}

func fillPairs(work []uint32, x []int8, n, j, start, end, g int) {
	if g == 1 {
		for t := start; t < end; t++ {
			y := x[t*n+j : t*n+j+4]
			work[0], work[1] = pair(y[0], y[1]), pair(y[2], y[3])
			work = work[2:]
		}
		return
	}
	for t := start; t < end; t += g {
		table := work[:2<<g]
		table[0], table[1] = 0, 0
		// Masks for padding positions are never read.
		for h := range min(g, end-t) {
			y := x[(t+h)*n+j : (t+h)*n+j+4]
			p, q := pair(y[0], y[1]), pair(y[2], y[3])
			step := 2 << h
			lo, hi := table[:step], table[step:2*step]
			for i := 0; i < step; i += 2 {
				hi[i], hi[i+1] = lo[i]+p, lo[i+1]+q
			}
		}
		work = work[2<<g:]
	}
}

func maskTwo(items []uint16, work []uint32, w int) (uint32, uint32) {
	var p, q uint32
	if w == 1 {
		for len(items) >= 4 {
			a := int(items[0]&4095) * 2
			b := int(items[1]&4095) * 2
			c := int(items[2]&4095) * 2
			d := int(items[3]&4095) * 2
			p += work[a] + work[b] + work[c] + work[d]
			q += work[a+1] + work[b+1] + work[c+1] + work[d+1]
			items = items[4:]
		}
		for _, v := range items {
			i := int(v&4095) * 2
			p += work[i]
			q += work[i+1]
		}
		return -p, -q
	}
	for len(items) >= 2 {
		a, b := items[0], items[1]
		i, j := int(a&4095)*2, int(b&4095)*2
		u, v := uint32(int16(a)>>12), uint32(int16(b)>>12)
		p += u*work[i] + v*work[j]
		q += u*work[i+1] + v*work[j+1]
		items = items[2:]
	}
	for _, v := range items {
		i := int(v&4095) * 2
		f := uint32(int16(v) >> 12)
		p += f * work[i]
		q += f * work[i+1]
	}
	return p, q
}
