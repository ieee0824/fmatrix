package mixedrank

import "math/rand/v2"

// Screen draws uniform cells with replacement. A true result means
// that a single assignment could satisfy two sampled savings marks.
// It does not guarantee any savings. False suggests skipping planning.
//
// Fix a shape and input independently of the random draws. If some
// assignment can save at least fraction f of dense multiplies under
// the pivot costs (including Sparse and Grouped), then with n draws
// the probability of false is at most (1-f)^n+n*f*(1-f)^(n-1).
// With n=24 and f=1/4 the bound is below 0.009031. This is a bound
// on arithmetic, not on elapsed time. Use independent draws per test.
func Screen(a []int64, d Shape, n int, rng *rand.Rand) (bool, error) {
	if !d.valid(len(a)) {
		return false, ErrShape
	}
	if n < 2 || rng == nil {
		return false, ErrOptions
	}
	p := newProbe(a, d)
	return p.twoMarks(n, func(int) int { return rng.IntN(len(a)) }), nil
}

type cellProbe struct {
	grid
	raw           []int64
	target, prior []uint16
}

func newProbe(a []int64, d Shape) *cellProbe {
	g := grid{Shape: d, nr: d.Rows / d.Height, nc: d.Cols / d.Width}
	cap := max(d.Height, d.Width)
	return &cellProbe{g, a, make([]uint16, cap), make([]uint16, cap)}
}

func (p *cellProbe) blockAt(k int) int {
	return k/p.Cols/p.Height*p.nc + k%p.Cols/p.Width
}

func (p *cellProbe) load(s side, e, t int, v []uint16) {
	start, step := s.at(e, t)
	for i := range v {
		v[i] = asField(p.raw[start])
		start += step
	}
}

// mark evaluates a single event for the assignment giving every
// candidate except skip to this side. Use natural block order, even
// if the downstream planner uses a different order or a different basis.
func (p *cellProbe) mark(cell int, row bool, skip int) bool {
	e := p.blockAt(cell)
	if e == skip {
		return false
	}
	s := p.side(row)
	line, stop := e/p.nc, e%p.nc
	pos, t := cell/p.Cols%p.Height, cell%p.Cols%p.Width
	if !row {
		line, stop = stop, line
		pos, t = t, pos
	}
	v, w := p.target[:s.dim], p.prior[:s.dim]
	p.load(s, e, t, v)
	at := 0
	for at < len(v) && v[at] == 0 {
		at++
	}
	if at == len(v) {
		return true
	}
	if pos == 0 || stop == 0 {
		return false
	}

	var b basis
scan:
	for j := range stop {
		x := s.block(line, j)
		if x == skip {
			continue
		}
		p.load(s, x, t, w)
		if pos == 1 {
			// A second multiply is reserved for each new direction.
			if w[at] == 0 {
				continue
			}
			for h, c := range v {
				if mult(c, w[at]) != mult(w[h], v[at]) {
					continue scan
				}
			}
			return true
		}
		i := b.reduce(w, nil)
		if i < 0 {
			continue
		}
		b = b.insert(w, nil, i, x)
		if len(b) == s.dim {
			return true
		}
	}
	return b.reduce(v, nil) < 0
}

// Two row marks are compatible (assign every block to its row),
// likewise two column marks. Opposite lines intersect at only one
// block. A pair is compatible iff one side can give up that block.
// Hence at most two extra tests suffice for an exact two-hit rule.
func (p *cellProbe) twoMarks(n int, draw func(int) int) bool {
	a, b := -1, -1
	for j := range n {
		cell := draw(j)
		if p.mark(cell, true, -1) {
			if a >= 0 {
				return true
			}
			a = cell
		}
		if p.mark(cell, false, -1) {
			if b >= 0 {
				return true
			}
			b = cell
		}
	}
	if a < 0 || b < 0 {
		return false
	}
	cross := p.blockAt(a)/p.nc*p.nc + p.blockAt(b)%p.nc
	return p.mark(a, true, cross) || p.mark(b, false, cross)
}
