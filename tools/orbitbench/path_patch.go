package main

// pathSpan holds either a row or a column of a forward difference.
// A row touches at most three positions. A source can affect its own
// row, the next two heads and the first nonhead within its run.
type pathSpan struct {
	at, scale [4]int32
	size      int
}

func (s *pathSpan) put(at, scale int32) {
	for j := 0; j < s.size; j++ {
		if s.at[j] == at {
			s.scale[j] += scale
			return
		}
	}
	s.at[s.size], s.scale[s.size] = at, scale
	s.size++
}

// Construct the columns of the signed difference operator from its
// actual inverse program. No assumption about the physical permutation.
func pathSpans(n int, steps []pathStep) []pathSpan {
	row := make([]pathSpan, n)
	for i := range row {
		row[i].put(int32(i), 1)
	}
	for j := len(steps) - 1; j >= 0; j-- {
		s := steps[j]
		src := &row[s.source()]
		for t := 0; t < src.size; t++ {
			v := -src.scale[t]
			if s.src < 0 {
				v = -v
			}
			row[s.dst].put(src.at[t], v)
		}
	}
	col := make([]pathSpan, n)
	for i, r := range row {
		for j := 0; j < r.size; j++ {
			if r.scale[j] != 0 {
				col[r.at[j]].put(int32(i), r.scale[j])
			}
		}
	}
	return col
}

type pathFix struct {
	i, j  int32
	value int64
}

// Removing one physical entry changes an outer product of two spans.
// Elect the coefficient using only unit-weight observations, then
// verify a strict majority on both those votes and the whole footprint.
// Preserve the candidate as a raw correction only if the final support
// including the direct correction decreases. No nonunit division.
func pathExtract(d []int64, m, k int, row, col []pathStep) []pathFix {
	dr, dc := pathSpans(m, row), pathSpans(k, col)
	var patch []pathFix
	for i := range dr {
		u := &dr[i]
		for j := range dc {
			v := &dc[j]
			if u.size*v.size <= 1 {
				continue
			}
			var at [16]int
			var scale [16]int64
			var value int64
			n, units, balance := 0, 0, 0
			for h := 0; h < u.size; h++ {
				base := int(u.at[h]) * k
				for l := 0; l < v.size; l++ {
					t := int64(u.scale[h]) * int64(v.scale[l])
					index := base + int(v.at[l])
					at[n], scale[n] = index, t
					n++
					if t != 1 && t != -1 {
						continue
					}
					units++
					x := t * d[index]
					if balance == 0 {
						value = x
					}
					if x == value {
						balance++
					} else {
						balance--
					}
				}
			}
			if value == 0 || balance == 0 {
				continue
			}
			gain, match, votes := 0, 0, 0
			for h := 0; h < n; h++ {
				old := d[at[h]]
				if old != 0 {
					gain++
				}
				if old == value*scale[h] {
					match++
					if scale[h] == 1 || scale[h] == -1 {
						votes++
					}
				} else {
					gain--
				}
			}
			if gain <= 1 || match <= n/2 || votes <= units/2 {
				continue
			}
			patch = append(patch, pathFix{int32(i), int32(j), value})
			for h := 0; h < n; h++ {
				d[at[h]] -= value * scale[h]
			}
		}
	}
	return patch
}
