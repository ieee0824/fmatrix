package worddot

// WorkLen gives the maximum number of uint32 words needed by Mul.
// One eight-value chunk uses two tables of 16 entries or one of 256.
func (l *Planes) WorkLen(group int) int {
	if l == nil || l.m <= 0 {
		return 0
	}
	g := (min(l.k, l.panel) + 7) / 8
	switch group {
	case 4:
		return 32 * g
	case 8:
		return 256 * g
	}
	return 0
}

func build4(table []uint32, a, b, c, d uint32) {
	_ = table[15]
	table[0], table[1], table[2], table[3] = 0, a, b, a+b
	table[4], table[5], table[6], table[7] = c, a+c, b+c, a+b+c
	for i := range 8 {
		table[8+i] = table[i] + d
	}
}

func build(table []uint32, v *[8]uint32, group int) {
	build4(table, v[0], v[1], v[2], v[3])
	if group == 4 {
		build4(table[16:], v[4], v[5], v[6], v[7])
		return
	}
	for i, x := range v[4:] {
		h := 16 << i
		lo, hi := table[:h], table[h:2*h]
		for j, t := range lo {
			hi[j] = t + x
		}
	}
}

func nibble(t []uint32, mask byte) uint32 {
	_ = t[31]
	return t[mask&15] + t[16+(mask>>4)]
}

// The left digit is the sum of its bit planes with a negative sign
// on the high plane. All sums, including table entries, may wrap.
func lookup(row []byte, table []uint32, w, group int) uint32 {
	var sum uint32
	if group == 8 {
		for len(row) > 0 {
			t := table[:256]
			switch w {
			case 4:
				sum += t[row[0]] + t[row[1]]<<1 + t[row[2]]<<2 - t[row[3]]<<3
			case 2:
				sum += t[row[0]] - t[row[1]]<<1
			case 1:
				sum -= t[row[0]]
			}
			table = table[256:]
			row = row[w:]
		}
		return sum
	}
	for len(row) > 0 {
		t := table[:32]
		switch w {
		case 4:
			sum += nibble(t, row[0]) + nibble(t, row[1])<<1 + nibble(t, row[2])<<2 - nibble(t, row[3])<<3
		case 2:
			sum += nibble(t, row[0]) - nibble(t, row[1])<<1
		case 1:
			sum -= nibble(t, row[0])
		}
		table = table[32:]
		row = row[w:]
	}
	return sum
}

func makeTables(dst []uint32, x []int8, n, j, start, end, columns, group int) {
	step := 32
	if group == 8 {
		step = 256
	}
	for t := start; t < end; t += 8 {
		var v [8]uint32
		size := min(8, end-t)
		if columns == 2 {
			for h := range size {
				i := (t+h)*n + j
				v[h] = pair(x[i], x[i+1])
			}
		} else {
			for h := range size {
				v[h] = uint32(x[(t+h)*n+j])
			}
		}
		build(dst, &v, group)
		dst = dst[step:]
	}
}

// Mul multiplies by a fresh k*n row-major signed byte matrix. group is
// 4 or 8, lanes is 1 or 2. Work may be dirty and cannot alias the result.
// The cost of all table construction is part of the operation.
func (l *Planes) Mul(dst []int32, x []int8, n, group, lanes int, work []uint32) error {
	if l == nil || !valid(len(dst), l.m, n) || !valid(len(x), l.k, n) {
		return ErrShape
	}
	need := l.WorkLen(group)
	if need == 0 || len(work) < need || (lanes != 1 && lanes != 2) {
		return ErrLayout
	}
	limit := l.panel
	for j := 0; j < n; j += lanes {
		columns := min(n-j, lanes)
		for base := 0; base < l.k; base += limit {
			end := min(base+limit, l.k)
			makeTables(work[:need], x, n, j, base, end, columns, group)
			count := (end - base + 7) / 8 * l.w
			at := base / 8 * l.w
			step := l.stride
			if l.banded {
				at *= l.m
				step = count
			}
			for i := range l.m {
				p := lookup(l.data[at:at+count], work[:need], l.w, group)
				at += step
				d := i*n + j
				if columns == 2 {
					a, b := split(p)
					if base > 0 {
						a += dst[d]
						b += dst[d+1]
					}
					dst[d], dst[d+1] = a, b
				} else {
					a := int32(p)
					if base > 0 {
						a += dst[d]
					}
					dst[d] = a
				}
			}
		}
	}
	return nil
}
