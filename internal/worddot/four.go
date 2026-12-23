package worddot

// four keeps one byte per output without a parent traversal. The
// origin of each byte is the lower bound plus a multiple of the known
// row sum. Its four values may all differ, even within one word.
type four struct {
	center, low [4]int32
	base, slope uint32
	except      int // one-based index, zero certifies all rows
}

func (l *Planes) fourBounds(x []int8, n, j, start, end int, mode Mode) (four, bool) {
	if mode == Direct {
		var f four
		u := int32(1 << (l.w - 1))
		for c := range 4 {
			var pos, neg int32
			for t := start; t < end; t++ {
				v := int32(x[t*n+j+c])
				pos += max(0, v)
				neg += max(0, -v)
				if (pos+neg)*(2*u-1) > 255 {
					return four{}, false
				}
			}
			f.low[c] = -u*pos - (u-1)*neg
			f.base -= uint32(f.low[c]) << (8 * c)
		}
		return f, true
	}
	var a allowance
	if mode == Budget {
		a = l.rule(start / l.panel)
	}
	f, ok := l.checkFour(x, n, j, start, end, mode, a)
	if !ok && mode == Budget && l.winner != nil && l.m > 1 {
		return l.tryExcept(x, n, j, start, end, a)
	}
	return f, ok
}

func (l *Planes) checkFour(x []int8, n, j, start, end int, mode Mode, a allowance) (four, bool) {
	var f four
	for c := range 4 {
		s := centeredEdge(x, n, j, start, end, c, -1, 1, mode, l.w, a)
		width := s.pos + s.neg
		low := -int32(s.neg)
		if mode == Median {
			u := int32(1 << (l.w - 1))
			width *= uint32(2*u - 1)
			low = -u*int32(s.pos) - (u-1)*int32(s.neg)
		}
		if width > 255 {
			return four{}, false
		}
		f.center[c], f.low[c] = s.center, low
		f.base -= uint32(low) << (8 * c)
		f.slope -= uint32(s.center) << (8 * c)
	}
	return f, true
}

// MulFour tries to place four original columns in a word before
// building any pairwise differences. Failure takes the ordinary
// two-column path. Only the centered modes require row sums.
func (l *Planes) MulFour(dst []int32, x []int8, n int, mode Mode, work []uint32) (TreeStats, error) {
	var stats TreeStats
	if l == nil || !valid(len(dst), l.m, n) || !valid(len(x), l.k, n) {
		return stats, ErrShape
	}
	if l.banded || len(work) < l.WorkLen(8) ||
		(mode != Direct && (l.sums == nil || (mode != Median && mode != Budget))) ||
		(mode == Budget && l.limits == nil) {
		return stats, ErrLayout
	}
	for j := 0; j < n; j += 4 {
		h := min(n-j, 4)
		for start := 0; start < l.k; start += l.panel {
			end := min(start+l.panel, l.k)
			if h == 4 {
				if f, ok := l.fourBounds(x, n, j, start, end, mode); ok {
					l.applyFour(dst, x, n, j, start, end, &f, work)
					if f.except != 0 {
						stats.Exceptions++
					}
					stats.Together++
					stats.Tables += (end - start + 7) / 8
					continue
				}
				stats.Split++
			}
			for c := 0; c < h; c += 2 {
				l.applyPair(dst, x, n, j+c, start, end, min(2, h-c), 8, work)
				stats.Tables += (end - start + 7) / 8
			}
		}
	}
	return stats, nil
}

func (l *Planes) applyFour(dst []int32, x []int8, n, j, start, end int, f *four, work []uint32) {
	at := 0
	for t := start; t < end; t += 8 {
		var v [8]uint32
		for r := range min(8, end-t) {
			a := (t+r)*n + j
			src := x[a : a+4]
			v[r] = uint32(src[0]) + uint32(src[1])<<8 + uint32(src[2])<<16 + uint32(src[3])<<24
		}
		build(work[at:at+256], &v, 8)
		at += 256
	}
	count := (end - start + 7) / 8 * l.w
	offset := start / 8 * l.w
	if f.center == [4]int32{} && f.except == 0 {
		for i := range l.m {
			p := lookup8(l.data[offset:offset+count], work, l.w) + f.base
			row := dst[i*n+j : i*n+j+4]
			a := int32(p&255) + f.low[0]
			b := int32((p>>8)&255) + f.low[1]
			c := int32((p>>16)&255) + f.low[2]
			d := int32(p>>24) + f.low[3]
			if start != 0 {
				a += row[0]
				b += row[1]
				c += row[2]
				d += row[3]
			}
			row[0], row[1], row[2], row[3] = a, b, c, d
			offset += l.stride
		}
		return
	}
	sums := l.sums[(start/l.panel)*l.m:][:l.m]
	for i, v := range sums {
		if i+1 == f.except {
			l.directRow(dst[i*n+j:i*n+j+4], x, n, j, start, end, offset)
			offset += l.stride
			continue
		}
		p := lookup8(l.data[offset:offset+count], work, l.w)
		s := int32(v)
		p += f.base + uint32(s)*f.slope
		row := dst[i*n+j : i*n+j+4]
		a := int32(p&255) + f.low[0] + s*f.center[0]
		b := int32((p>>8)&255) + f.low[1] + s*f.center[1]
		c := int32((p>>16)&255) + f.low[2] + s*f.center[2]
		d := int32(p>>24) + f.low[3] + s*f.center[3]
		if start != 0 {
			a += row[0]
			b += row[1]
			c += row[2]
			d += row[3]
		}
		row[0], row[1], row[2], row[3] = a, b, c, d
		offset += l.stride
	}
}
