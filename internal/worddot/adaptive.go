package worddot

// TreeStats separates successful three- and four-column panels from
// the guaranteed pair fallback. Tables counts eight-term tables, each
// rebuilt for the fresh right matrix.
type TreeStats struct {
	Together, Split, Tables int
	Exceptions              int // included in Together, at most one row per panel
}

// Select a fixed panel or the longest prefix ending on an eight-byte
// group boundary. The last group of the whole product may be short.
// Failure means even the first group cannot fit (or the fixed panel
// does not fit). In that case the caller uses pairs for the full panel.
func choose(x []int8, n, j, h, w, base, end int, mode Mode, adaptive bool, caps allowance) (tree, int, bool) {
	var g graph
	if !adaptive {
		if mode >= First {
			g.centered(x, n, j, h, base, end, mode, w, caps)
		} else {
			g.extend(x, n, j, h, base, end, mode)
		}
		t := g.selectTree(h, w, mode)
		return t, end, t.width <= 32
	}
	var best tree
	for at := base; at < end; at += 8 {
		g.extend(x, n, j, h, at, min(at+8, end), mode)
		cur := g.selectTree(h, w, mode)
		if cur.width > 32 {
			if at == base {
				return tree{}, end, false
			}
			return best, at, true
		}
		best = cur
	}
	return best, end, true
}

// MulTree tries three or four columns per word, with a final group
// allowed to be smaller. It includes searching, building, decoding and
// the fixed two-column fallback. The left must be in row order because
// the height of a panel can depend on X.
func (l *Planes) MulTree(dst []int32, x []int8, n, columns int, mode Mode, adaptive bool, work []uint32) (TreeStats, error) {
	var stats TreeStats
	if l == nil || !valid(len(dst), l.m, n) || !valid(len(x), l.k, n) {
		return stats, ErrShape
	}
	if l.banded || columns < 3 || columns > 4 || mode > Budget || len(work) < l.WorkLen(8) ||
		(mode >= First && (adaptive || l.sums == nil)) || (mode == Budget && l.limits == nil) {
		return stats, ErrLayout
	}
	for j := 0; j < n; j += columns {
		h := min(columns, n-j)
		for base := 0; base < l.k; {
			end := min(base+l.panel, l.k)
			if h > 2 {
				var caps allowance
				if mode == Budget {
					caps = l.rule(base / l.panel)
				}
				tr, stop, ok := choose(x, n, j, h, l.w, base, end, mode, adaptive, caps)
				if ok {
					l.applyTree(dst, x, n, j, base, stop, &tr, work)
					stats.Together++
					stats.Tables += (stop - base + 7) / 8
					base = stop
					continue
				}
				stats.Split++
			}
			for col := 0; col < h; col += 2 {
				l.applyPair(dst, x, n, j+col, base, end, min(2, h-col), 8, work)
				stats.Tables += (end - base + 7) / 8
			}
			base = end
		}
	}
	return stats, nil
}

func (l *Planes) applyTree(dst []int32, x []int8, n, j, base, end int, tr *tree, work []uint32) {
	at := 0
	for t := base; t < end; t += 8 {
		var v [8]uint32
		for r := range min(8, end-t) {
			a := (t+r)*n + j
			v[r] = tr.encode(x[a : a+tr.count])
		}
		build(work[at:at+256], &v, 8)
		at += 256
	}
	count := (end - base + 7) / 8 * l.w
	offset := base / 8 * l.w
	var sums []int16
	if l.sums != nil {
		sums = l.sums[(base/l.panel)*l.m:]
	}
	for i := range l.m {
		p := lookup8(l.data[offset:offset+count], work, l.w)
		var sum int32
		if sums != nil {
			sum = int32(sums[i])
		}
		tr.decode(dst[i*n+j:i*n+j+tr.count], p, base > 0, sum)
		offset += l.stride
	}
}
