package residual

import "math"

// Merge two pairs of L1 and Linf bounds using both orientations of
// Holder's inequality. Each bound uses the common grid of its operand.
func innerGrid(a Grid, aMax uint64, b Grid, bMax uint64) Grid {
	units := min(uint64(over), a.Units*bMax, b.Units*aMax)
	if units == 0 {
		return Grid{}
	}
	return Grid{a.Exponent + b.Exponent, units}
}

// PeakGrid certifies Mul, MulRuns, MulMerged, Rows and Intervals by
// bounding all residual and restored rows and columns. This is a
// second sufficient test, useful if ProductGrid counts many repeated
// changes along the same path. It can also be weaker if the grids of
// different inner axes have very different exponents.
// O(m+n+k+nnz) time. Natural right paths need O(m+n+k) scratch;
// other column forests also need a transpose of the right residuals.
func (p *Plan) PeakGrid() Grid {
	if p.stats.Products == 0 {
		return Grid{}
	}
	a, x := p.Left().rowBounds(true)
	r := &p.right
	if p.n == 1 || len(p.reset) != 0 && p.stats.ColLinks == p.n-1 {
		var g Grid
		for i, v := range r.value {
			g.step(v, i == 0)
		}
		z := newColumnNorms(g, p.n)
		for t := range p.k {
			var v int32
			for j := r.offset[t]; j < r.offset[t+1]; j++ {
				v = z.update(v, r.index[j], r.value[j])
				if z.high >= over {
					return Grid{a.Exponent + g.Exponent, over}
				}
			}
		}
		b, y := z.bounds()
		return innerGrid(a, x, b, y)
	}
	b, y := p.transposedRight().rowBounds(true)
	return innerGrid(a, x, b, y)
}

// Counting transpose for a right forest with arbitrary dependencies.
// The path case reads the original CSR lists instead.
func (p *Plan) transposedRight() Left {
	r := &p.right
	s := side{forest: r.forest}
	s.offset = make([]uint32, p.n+1)
	for _, j := range r.index {
		s.offset[j+1]++
	}
	for i := range p.n {
		s.offset[i+1] += s.offset[i]
	}
	pos := append([]uint32(nil), s.offset[:p.n]...)
	s.index = make([]uint32, len(r.index))
	s.value = make([]float32, len(r.value))
	for t := range p.k {
		for h := r.offset[t]; h < r.offset[t+1]; h++ {
			j := r.index[h]
			s.index[pos[j]], s.value[pos[j]] = uint32(t), r.value[h]
			pos[j]++
		}
	}
	return Left{p.n, p.k, s}
}

type columnNorms struct {
	g           Grid
	c           coefficients
	diff, terms []int64
	points      []int64
	high        int64
}

func newColumnNorms(g Grid, n int) columnNorms {
	return columnNorms{g: g, c: coefficients{scale: math.Ldexp(1, -g.Exponent)}, diff: make([]int64, n), terms: make([]int64, n)}
}

// A change at column j affects all later persistent column norms by
// the difference of two magnitudes. Aggregate those differences first.
func (z *columnNorms) update(old int32, j uint32, v float32) int32 {
	x, ok := z.c.toUnits(v)
	if !ok {
		z.high = over
		return 0
	}
	next := old + x
	z.high = max(z.high, abs32(x), abs32(next))
	z.diff[j] += abs32(next) - abs32(old)
	z.terms[j] += abs32(x)
	return next
}

func (z *columnNorms) bounds() (Grid, uint64) {
	var current int64
	for j, d := range z.diff {
		current += d
		obs := current
		if len(z.points) > 0 {
			obs += z.points[j]
		}
		z.g.include(max(obs, z.terms[j]))
	}
	return z.g, uint64(z.high)
}

// PeakGrid bounds every update, prefix and partial point correction of
// a two-sided state product. It needs O(n+k) scratch and time linear
// in the two compressed inputs and their dimensions.
func (q *StateProduct) PeakGrid() Grid {
	if q.products == 0 {
		return Grid{}
	}
	a, x := q.left.updateBounds()
	var g Grid
	for i, e := range q.entries {
		g.step(e.x, i == 0)
	}
	z := newColumnNorms(g, q.n)
	z.points = make([]int64, q.n)
	for t, mid := range q.split {
		h, end := q.offset[t], q.offset[t+1]
		var v int32
		for b := mid; b < end; b++ {
			e := q.entries[b]
			for h < mid && q.entries[h].j <= e.j {
				u := q.entries[h]
				v = z.update(v, u.j, u.x)
				if z.high >= over {
					return Grid{a.Exponent + g.Exponent, over}
				}
				h++
			}
			d, ok := z.c.toUnits(e.x)
			if !ok {
				return Grid{a.Exponent + g.Exponent, over}
			}
			z.points[e.j] += abs32(d)
			z.high = max(z.high, abs32(v)+abs32(d))
			if z.high >= over {
				return Grid{a.Exponent + g.Exponent, over}
			}
		}
		for ; h < mid; h++ {
			u := q.entries[h]
			v = z.update(v, u.j, u.x)
			if z.high >= over {
				return Grid{a.Exponent + g.Exponent, over}
			}
		}
	}
	b, y := z.bounds()
	return innerGrid(a, x, b, y)
}

// The right sweep adds x*U before the point corrections x*V.
// During this interval the base and the update can have different
// right coefficients. Bound their magnitudes separately.
func (p *Baseline) updateBounds() (Grid, uint64) {
	var g Grid
	for h, e := range p.entries {
		g.step(e.x, h == 0)
	}
	c := coefficients{v: make([]int32, p.k), scale: math.Ldexp(1, -g.Exponent)}
	var high int64
	for i, mid := range p.split {
		terms := c.norm
		for _, e := range p.entries[p.offset[i]:mid] {
			x, ok := c.toUnits(e.x)
			if !ok {
				return Grid{g.Exponent, over}, over
			}
			high = max(high, abs32(c.v[e.j])+abs32(x))
			if high >= over {
				return Grid{g.Exponent, over}, over
			}
			terms += abs32(x)
			c.change(e.j, x)
		}
		g.include(terms)
		terms = c.norm
		for _, e := range p.entries[mid:p.offset[i+1]] {
			x, ok := c.toUnits(e.x)
			if !ok {
				return Grid{g.Exponent, over}, over
			}
			high = max(high, abs32(c.v[e.j])+abs32(x))
			if high >= over {
				return Grid{g.Exponent, over}, over
			}
			terms += abs32(x)
		}
		g.include(terms)
	}
	return g, uint64(high)
}
