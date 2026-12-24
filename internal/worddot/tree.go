package worddot

import "math/bits"

// Mode selects the permitted ways to predict another column of X.
// Direct uses only the zero parent. Anchor also allows subtracting
// the first column. Signed considers every parent and both signs.
// Dyadic also takes out the largest common power of two per edge.
// First and Median center residuals before Dyadic and use fixed row sums.
// Budget also uses the two sign-specific mass bounds of the left panel.
type Mode uint8

const (
	Direct Mode = iota
	Anchor
	Signed
	Dyadic
	First
	Median
	Budget
)

// One graph covers at most four columns and a virtual zero column.
// An uncentered sum or difference lies in [-256,255]. Subtracting
// an observed value gives magnitude <= 510 within a panel of <= 256 terms.
type magnitude struct {
	pos, neg, used uint32
	center         int32
}

func (s *magnitude) add(x int32) {
	if x < 0 {
		s.neg += uint32(-x)
	} else {
		s.pos += uint32(x)
	}
	s.used |= uint32(x)
}

type differences struct{ minus, plus magnitude }
type graph [5][5]differences

// Store each unordered edge once with the larger index first.
func (g *graph) extend(x []int8, n, j, h, lo, hi int, mode Mode) {
	for t := lo; t < hi; t++ {
		row := x[t*n+j : t*n+j+h]
		for col, a := range row {
			i := col + 1
			v := int32(a)
			g[i][0].minus.add(v)
			switch mode {
			case Direct:
			case Anchor:
				if i > 1 {
					g[i][1].minus.add(v - int32(row[0]))
				}
			default:
				for k, b := range row[:col] {
					d := &g[i][k+1]
					d.minus.add(v - int32(b))
					d.plus.add(v + int32(b))
				}
			}
		}
	}
}

type edge struct {
	child, parent int
	sign          int32
	factor, shift uint
	mask          uint32
	low, center   int32
}

type choice struct {
	cost uint32
	edge edge
}

func (s *magnitude) width(mode Mode) (uint32, uint) {
	var shift uint
	if mode >= Dyadic && s.used != 0 {
		shift = uint(bits.TrailingZeros32(s.used))
	}
	return (s.pos + s.neg) >> shift, shift
}

func (g *graph) candidate(i, parent, w int, mode Mode) choice {
	pair := &g[max(i, parent)][min(i, parent)]
	sign := int32(1)
	s := pair.minus
	cost, factor := s.width(mode)
	if parent != 0 && mode >= Signed {
		if c, f := pair.plus.width(mode); c < cost {
			cost, factor, sign, s = c, f, -1, pair.plus
		}
	}
	if parent > i && sign == 1 {
		s.pos, s.neg = s.neg, s.pos
		s.center = -s.center
	}
	b := int32(1 << (w - 1))
	low := -b*int32(s.pos>>factor) - (b-1)*int32(s.neg>>factor)
	if mode == Budget {
		low = -int32(s.neg >> factor)
	}
	return choice{cost, edge{child: i, parent: parent, sign: sign, factor: factor, low: low, center: s.center}}
}

type tree struct {
	order        [4]edge
	count, width int
	bias         uint32
}

// Prim's order also gives the order for decoding. Minimize normalized
// absolute mass. Its monotone bit-length transform has the same MST.
func (g *graph) selectTree(h, w int, mode Mode) tree {
	var out tree
	var offer [5]choice
	seen := uint(1)
	current := 0
	for z := range h {
		best := 0
		for i := 1; i <= h; i++ {
			if seen&(1<<i) != 0 {
				continue
			}
			if current == 0 || mode >= Signed || mode == Anchor && current == 1 {
				c := g.candidate(i, current, w, mode)
				if current == 0 || c.cost < offer[i].cost {
					offer[i] = c
				}
			}
			if best == 0 || offer[i].cost < offer[best].cost {
				best = i
			}
		}
		if mode == Anchor && z == 0 {
			// This is a directed control. The anchor must be decoded first.
			best = 1
		}
		c := offer[best]
		width := bits.Len32(c.cost * ((1 << w) - 1))
		if mode == Budget {
			width = bits.Len32(c.cost)
		}
		e := c.edge
		e.shift = uint(out.width)
		e.mask = uint32(1)<<width - 1
		out.order[z] = e
		out.bias -= uint32(e.low) << e.shift
		out.width += width
		seen |= 1 << best
		current = best
	}
	out.count = h
	return out
}

func (t *tree) encode(x []int8) uint32 {
	var z uint32
	for i := range t.count {
		e := &t.order[i]
		r := int32(x[e.child-1]) - e.center
		if e.parent != 0 {
			r -= e.sign * int32(x[e.parent-1])
		}
		z += uint32(r>>e.factor) << e.shift
	}
	return z
}

// Parent values must be from this panel. Adding the old result before
// all descendants have used the parent would double count old panels.
func (t *tree) decode(dst []int32, p uint32, add bool, rowSum int32) {
	var y [5]int32
	p += t.bias
	for i := range t.count {
		e := &t.order[i]
		d := int32((p>>e.shift)&e.mask) + e.low
		y[e.child] = e.sign*y[e.parent] + d<<e.factor + rowSum*e.center
	}
	if add {
		for i := range t.count {
			dst[i] += y[i+1]
		}
	} else {
		for i := range t.count {
			dst[i] = y[i+1]
		}
	}
}
