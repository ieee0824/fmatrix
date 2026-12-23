package worddot

// PackCentered retains one row sum per fixed panel, in addition to the
// bit planes. q*2^(w-1) <= 256, so the sum fits in a signed halfword.
func PackCentered(a []int8, m, k, w, q int) (*Planes, error) {
	return packCentered(a, m, k, w, q, false, false)
}

func packCentered(a []int8, m, k, w, q int, limited, ranked bool) (*Planes, error) {
	extra := 0
	if limited {
		extra = 4
	}
	if ranked {
		if PanelLen(w) == 0 {
			return nil, ErrWidth
		}
		extra += (1 << w) - 1
	}
	if _, err := packedStride(len(a), m, k, w, q, true, extra); err != nil {
		return nil, err
	}
	l, err := PackPanel(a, m, k, w, q, false)
	if err != nil {
		return nil, err
	}
	panels := (k + q - 1) / q
	l.sums = make([]int16, m*panels)
	if limited {
		l.limits = make([]budget, panels)
	}
	if ranked {
		l.levels = make([]byte, panels*(extra-4))
	}
	for i := range m {
		for p := range panels {
			var sum int16
			row := a[i*k+p*q : i*k+min((p+1)*q, k)]
			if ranked {
				recordLevels(l.levels[p*(extra-4):(p+1)*(extra-4)], row, w)
			}
			if limited {
				var pos, neg uint16
				for _, v := range row {
					if v > 0 {
						pos += uint16(v)
					} else {
						neg += uint16(-int16(v))
					}
				}
				l.limits[p].pos = max(l.limits[p].pos, pos)
				l.limits[p].neg = max(l.limits[p].neg, neg)
				sum = int16(pos) - int16(neg)
			} else {
				for _, x := range row {
					sum += int16(x)
				}
			}
			l.sums[p*m+i] = sum
		}
	}
	return l, nil
}

// edgeValue returns a residual in [-256,255]. An absent parent is
// represented by parent < 0. base points to the first column of a group.
func edgeValue(x []int8, base, c, parent int, sign int32) int32 {
	value := int32(x[base+c])
	if parent >= 0 {
		value -= sign * int32(x[base+parent])
	}
	return value
}

// Only low bits of used matter. Subtracting any observed value gives
// the same common power of two as subtracting the first observation.
func centeredEdge(x []int8, n, j, lo, hi, c, parent int, sign int32, mode Mode, w int, caps allowance) magnitude {
	first := edgeValue(x, lo*n+j, c, parent, sign)
	if mode == First {
		s := magnitude{center: first}
		for t := lo + 1; t < hi; t++ {
			s.add(edgeValue(x, t*n+j, c, parent, sign) - first)
		}
		return s
	}
	var hist [512]uint16
	var total int32
	var used uint32
	low, high := first, first
	for t := lo; t < hi; t++ {
		r := edgeValue(x, t*n+j, c, parent, sign)
		low = min(low, r)
		high = max(high, r)
		hist[r+256]++
		total += r
		used |= uint32(r - first)
	}
	size := int32(hi - lo)
	var count, sum int32
	for v := low; v < 256; v++ {
		f := int32(hist[v+256])
		if 2*(count+f) >= size {
			if mode == Budget {
				pos, neg := caps.bounds(&hist, low, v, high, w)
				return magnitude{pos: pos, neg: neg, used: used, center: v}
			}
			below := count*v - sum
			above := total - size*v + below
			return magnitude{pos: uint32(above), neg: uint32(below), used: used, center: v}
		}
		sum += v * f
		count += f
	}
	panic("empty panel")
}

func (g *graph) centered(x []int8, n, j, h, lo, hi int, mode Mode, w int, caps allowance) {
	for c := range h {
		for p := -1; p < c; p++ {
			d := &g[c+1][p+1]
			d.minus = centeredEdge(x, n, j, lo, hi, c, p, 1, mode, w, caps)
			if p >= 0 {
				d.plus = centeredEdge(x, n, j, lo, hi, c, p, -1, mode, w, caps)
			}
		}
	}
}
