package factorgrid

func transposeCore(d core, l Layout) (core, Layout) {
	a := make([]Axis, len(l.Axes))
	for i, g := range l.Axes {
		a[i] = Axis{g.Cols, g.Rows}
	}
	return core{d.src.transpose(), d.col, d.row, d.in, d.out}, Layout{l.Width, l.Height, a, l.Col, l.Row}
}

// Left and dual are the gcd sections D and E at the same cut,
// indexed in the original order of digits. If the moving axis has
// just two outputs, both sections after the cut are recoverable
// locally. Wider outputs require an additional E at the new cut.
func (c *crossing) atCut(left, dual, after *planner, i, n, step int) {
	a := left.l.Axes[i]
	r, b := a.Rows, a.Cols
	c.d, c.a, c.count, c.backward = left.d, a, n/b, true
	for pos := range c.count {
		x, t := pos/step, pos%step
		start := x*b*step + t
		row := left.row[start]
		src := c.in[pos*b : (pos+1)*b]
		for j := range b {
			z := start + j*step
			col := dual.row[z]
			p := left.d.at(row, col) / left.old[z]
			src[j] = divisor{col, [2]uint64{p, dual.old[z]}}
		}
		for h := range r {
			ref := row + h*left.rs[i]
			var g, q uint64
			for _, s := range src {
				v := left.d.at(ref, s.index)
				g = gcd(g, v/s.div[0])
				q = gcd(q, v/s.div[1])
			}
			if q%g != 0 {
				c.backward = false
			}
			if r > 2 {
				z := (x*r+h)*step + t
				q = left.d.at(ref, src[0].index) / after.old[z]
			}
			c.out[pos*r+h] = divisor{ref, [2]uint64{g, q}}
		}
	}
}

// A prefix of the transposed circuit is the suffix in the original.
// Its state bit thus has the opposite meaning.
func (c transitions) reversed() transitions {
	return transitions{{c[1][1], c[0][1]}, {c[1][0], c[0][0]}}
}
