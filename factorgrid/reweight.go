package factorgrid

// CompileReweighted uses the axis order, arithmetic counts and workspace
// of CompileShared. At each intermediate boundary it may move all common
// factors from the outgoing side to the incoming side. It minimizes table
// plus index bytes over these binary choices, preserving integer paths.
// Total time O(m*n), auxiliary space O(m+n) words on fixed-width inputs.
func CompileReweighted(a []int64, m, n int) (*Matrix, error) {
	v, err := source(a, m, n)
	if err != nil {
		return nil, err
	}
	col, row := v.coordinates(), v.transpose().coordinates()
	l := v.connect(row, col)
	p, d := strip(v, l)
	if !mayMove(l.Axes) {
		p.build(d, l.Axes, true)
		return p, nil
	}
	c := newCrossing(max(l.Height, l.Width))
	prices := make([]transitions, len(l.Axes))
	for i, w := range windows(l) {
		c.direct(d, w)
		prices[i] = c.prices()
	}
	bits, _ := directions(prices)
	p.rebuild(c, d, l, bits)
	return p, nil
}

// Prefix output digits all binary, or remaining input digits all
// binary, imply g=1 at the boundary. Check whether any other cut exists.
func mayMove(axes []Axis) bool {
	seen := false
	for _, a := range axes {
		if seen && a.Cols > 2 {
			return true
		}
		seen = seen || a.Rows > 2
	}
	return false
}

type window struct {
	Axis
	prefix, suffix, tail int
}

func windows(l Layout) []window {
	prefix, suffix, tail := 1, l.Width, l.Height
	out := make([]window, len(l.Axes))
	for i, a := range l.Axes {
		suffix /= a.Cols
		tail /= a.Rows
		out[i] = window{a, prefix, suffix, tail}
		prefix *= a.Rows
	}
	return out
}

// Use the reference row and column of each rank-one block, never
// the full block. The lengths of all these sections sum to O(p*q)
// over the whole order, for a p by q core.
func (c *crossing) direct(d core, w window) {
	c.d, c.a, c.count, c.backward = d, w.Axis, w.prefix*w.suffix, true
	r, b := w.Rows, w.Cols
	for x := range w.prefix {
		ref := x * r * w.tail
		for v := range w.suffix {
			pos := x*w.suffix + v
			left := c.in[pos*b : (pos+1)*b]
			for j := range b {
				col := j*w.suffix + v
				a := d.at(ref, col)
				g := a
				for u := col + b*w.suffix; u < len(d.col) && g != 1; u += b * w.suffix {
					g = gcd(g, d.at(ref, u))
				}
				e := a
				for z := 1; z < r*w.tail && e != 1; z++ {
					e = gcd(e, d.at(ref+z, col))
				}
				left[j] = divisor{col, [2]uint64{a / g, e}}
			}
			for h := range r {
				row := ref + h*w.tail
				var g, q uint64
				for _, s := range left {
					a := d.at(row, s.index)
					g = gcd(g, a/s.div[0])
					q = gcd(q, a/s.div[1])
				}
				// The 1->0 transfer must divide every entry of Z by g.
				if q%g != 0 {
					c.backward = false
				}
				a := d.at(row, v)
				e := a
				for z := 1; z < w.tail && e != 1; z++ {
					e = gcd(e, d.at(row+z, v))
				}
				c.out[pos*r+h] = divisor{row, [2]uint64{g, a / e}}
			}
		}
	}
}

// A zero bit keeps g on the outgoing side. Both endpoint bits
// are fixed to zero. Break equal prices by fewer nonzero bits.
func directions(cost []transitions) ([]int, uint64) {
	type score struct {
		bytes uint64
		ones  int
	}
	next := [2]score{{}, {bytes: forbidden}}
	pick := make([][2]int, len(cost))
	for i := len(cost) - 1; i >= 0; i-- {
		var best [2]score
		for a := range 2 {
			best[a].bytes = forbidden
			for b := range 2 {
				v := cost[i][a][b]
				if v == forbidden || next[b].bytes == forbidden {
					continue
				}
				z := score{v + next[b].bytes, b + next[b].ones}
				t := best[a]
				if z.bytes < t.bytes || z.bytes == t.bytes && z.ones < t.ones {
					best[a], pick[i][a] = z, b
				}
			}
		}
		next = best
	}
	path := make([]int, len(cost)+1)
	for i, p := range pick {
		path[i+1] = p[path[i]]
	}
	return path, next[0].bytes
}

func (p *Matrix) rebuild(c *crossing, d core, l Layout, path []int) {
	any := false
	for _, b := range path {
		any = any || b != 0
	}
	if !any {
		p.build(d, l.Axes, true)
		return
	}
	p.live = p.w
	tmp := 0
	for i, w := range windows(l) {
		c.direct(d, w)
		p.stages[i] = c.emit(path[i], path[i+1], w.suffix)
		p.live = max(p.live, w.prefix*w.Rows*w.suffix)
		tmp = max(tmp, min(w.Rows, w.Cols))
	}
	p.work = p.live + tmp
}
