package factorgrid

import "math/bits"

// Each row ID precedes every (complemented) column ID. Stable ordering
// by mask therefore splits a run into one contiguous list for each side.
type centerHit struct {
	mask  uint64
	index int
}

func (c *centerCompiler) subsets(rows, cols []centerLabel, fn func(uint64, []int, []int)) {
	total := 0
	for _, side := range [][]centerLabel{rows, cols} {
		for _, x := range side {
			s := bits.OnesCount64(x.mask)
			if s == 64 || !c.spend(uint64(1)<<s) {
				c.full = true
				return
			}
			total += 1 << s
		}
	}
	hits := make([]centerHit, 0, total)
	for k, side := range [][]centerLabel{rows, cols} {
		for j, x := range side {
			id := j
			if k > 0 {
				id = ^j
			}
			for t := x.mask; ; t = (t - 1) & x.mask {
				hits = append(hits, centerHit{t, id})
				if t == 0 {
					break
				}
			}
		}
	}
	order := linearOrder(total, func(i int) uint64 { return hits[i].mask })
	for len(order) > 0 && !c.full {
		t := hits[order[0]].mask
		split, i := 0, 0
		for i < len(order) && hits[order[i]].mask == t {
			j := hits[order[i]].index
			if j >= 0 {
				split++
			} else {
				j = ^j
			}
			order[i] = j
			i++
		}
		if split > 0 && split < i {
			fn(t, order[:split:split], order[split:i:i])
		}
		order = order[i:]
	}
}

// Keep the position of each input, so that row distribution needs
// no dictionary lookup. All offsets are between -64 and 64.
func centerCells(b *linearBuilder, z []centerLabel, ids []int, columns bool) ([]centerCell, []int) {
	var index [129]int
	var back []int
	if !columns {
		back = make([]int, len(ids))
	}
	cells := make([]centerCell, 0, min(129, len(ids)))
	for j, i := range ids {
		r := z[i]
		a := r.offset + 64
		if index[a] == 0 {
			cells = append(cells, centerCell{offset: r.offset})
			index[a] = len(cells)
		}
		k := index[a] - 1
		if columns {
			cells[k].value = b.add(cells[k].value, r.value)
		} else {
			back[j] = k
		}
	}
	return cells, back
}

func (c *centerCompiler) termRows(rows, cols []centerLabel, ix, iy []int, t uint64, radius int) {
	if len(ix) == 0 || len(iy) == 0 || c.full {
		return
	}
	a, back := centerCells(&c.linearBuilder, rows, ix, false)
	b, _ := centerCells(&c.linearBuilder, cols, iy, true)
	pop := bits.OnesCount64
	h, l := pop(t), pop(t&(c.p^c.q))
	if radius > 0 {
		u := 2 * (pop(t&c.q) - 2*pop(t&c.p&c.q))
		v := 2 * (pop(t&c.p) - 2*pop(t&c.p&c.q))
		c.delta.boundary(&c.linearBuilder, a, b, h, l, u, v, radius)
	} else {
		c.delta.direct(&c.linearBuilder, a, b, h, l)
	}
	for j, i := range ix {
		rows[i].value = c.add(rows[i].value, a[back[j]].value)
	}
}

func (c *centerCompiler) expand(rows, cols []centerLabel) {
	c.subsets(rows, cols, func(t uint64, ix, iy []int) {
		c.termRows(rows, cols, ix, iy, t, 0)
	})
}

// The incidence cap forces d<28 even on 64-bit hosts. For every
// possible band p=min(1,256 log2(N)/N)=1, so the proof's guaranteed
// suffix is all the coordinates. The non-saturated rule is tested
// separately in tools/centercheck/conditional.
type centerBand struct{ rows, cols []int }

func (b *centerBand) crowded(n int) bool { return max(len(b.rows), len(b.cols)) > n*n }
func centerCut(z []centerLabel, ids []int, n int) (inside, outside []int) {
	for _, i := range ids {
		if bits.OnesCount64(z[i].mask) <= n {
			inside = append(inside, i)
		} else {
			outside = append(outside, i)
		}
	}
	return
}

func (c *centerCompiler) buckets() {
	var bands [9]centerBand
	for side, z := range [][]centerLabel{c.rows, c.cols} {
		for i, x := range z {
			s := bits.OnesCount64(x.mask)
			for j := 2; 1<<j < 8*s; j++ {
				if 1<<j < s {
					continue
				}
				b := &bands[j]
				if side == 0 {
					b.rows = append(b.rows, i)
				} else {
					b.cols = append(b.cols, i)
				}
			}
		}
	}
	c.subsets(c.rows, c.cols, func(t uint64, ix, iy []int) {
		if t == 0 {
			// Degree zero is taken once, including all empty labels.
			c.termRows(c.rows, c.cols, ix, iy, 0, 0)
			return
		}
		j := 2 + bits.Len(uint(bits.OnesCount64(t)-1))
		n := 1 << j
		sx, lx := centerCut(c.rows, ix, n)
		sy, ly := centerCut(c.cols, iy, n)
		// Large rows times all columns, then small rows times large columns.
		c.termRows(c.rows, c.cols, lx, iy, t, 0)
		c.termRows(c.rows, c.cols, sx, ly, t, 0)
		if !bands[j].crowded(n) {
			return
		}
		radius := 0
		if max(len(sx), len(sy)) <= n*n {
			radius = 1 << ((3*j + 4) / 5)
		}
		c.termRows(c.rows, c.cols, sx, sy, t, radius)
	})
	for j, b := range bands {
		n := 1 << j
		if len(b.rows) == 0 || len(b.cols) == 0 || b.crowded(n) {
			continue
		}
		// The prefix is empty. Close the whole band once per eligible
		// pair, including pairs whose common residual is empty.
		if !c.spend(uint64(len(b.rows)) * uint64(len(b.cols))) {
			return
		}
		for _, i := range b.rows {
			if c.full {
				return
			}
			x := c.rows[i]
			for _, k := range b.cols {
				y := c.cols[k]
				hit := x.mask & y.mask
				neg := bits.OnesCount64(hit & (c.p ^ c.q))
				pos := bits.OnesCount64(hit) - neg
				a := c.delta.close(0, 0, x.offset+y.offset, pos, neg, n/8+1, n/4)
				x.value = c.add(x.value, c.scale(y.value, a))
			}
			c.rows[i].value = x.value
		}
	}
}
