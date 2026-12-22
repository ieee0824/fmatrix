package residual

import "math"

// Covers reports whether every value is a finite multiple of 2^Exponent
// with absolute coefficient at most Units. It requires a valid FP32 grid
// and rejects negative zero. There is no need to scan a new right operand
// when the producer already guarantees this property.
func (g Grid) Covers(b []float32) bool {
	if !g.Exact() {
		return false
	}
	if g.Units == 0 {
		for _, x := range b {
			if math.Float32bits(x) != 0 {
				return false
			}
		}
		return true
	}
	scale := math.Ldexp(1, -g.Exponent)
	for _, v := range b {
		u := math.Float32bits(v)
		x := float64(math.Float32frombits(u&0x7fffffff)) * scale
		if u == 1<<31 || !(x <= float64(g.Units)) || x != float64(uint32(x)) {
			return false
		}
	}
	return true
}

// ExactWith proves exact arithmetic for the product of a PeakGrid and
// any conforming right operand. Both grids must fit in FP32. A false
// result need not imply actual rounding. Assumes gradual underflow.
func (g Grid) ExactWith(rhs Grid) bool {
	return g.Exact() && rhs.Exact() && (g.Units == 0 || rhs.Units == 0 ||
		Grid{g.Exponent + rhs.Exponent, g.Units * rhs.Units}.Exact())
}

// Track coefficients in units of the finest step in the input. Every
// accepted norm is at most 2^24. Each row changes a given index at most
// once in each section. A sum before the next check fits in int64:
// at most 2^31-1 coordinates of magnitude at most 2^25.
type coefficients struct {
	v     []int32
	scale float64
	norm  int64
}

func abs32(x int32) int64 { return int64(max(x, -x)) }

func (v *coefficients) change(t uint32, x int32) {
	old := v.v[t]
	v.v[t] = old + x
	v.norm += abs32(old+x) - abs32(old)
}

func (g *Grid) include(norm int64) bool {
	g.Units = max(g.Units, min(uint64(over), uint64(norm)))
	return g.Units < over
}

func (g *Grid) step(x float32, first bool) {
	var t Grid
	t.term(x)
	if first || t.Exponent < g.Exponent {
		g.Exponent = t.Exponent
	}
}

// toUnits returns the coefficient on a common grid. Avoid an out of
// range conversion even for operands with widely differing exponents.
func (v *coefficients) toUnits(x float32) (int32, bool) {
	y := float64(x) * v.scale
	if math.Abs(y) > 1<<24 {
		return 0, false
	}
	return int32(y), true
}

// PeakGrid bounds every linear form in Left.Mul on a common grid.
// It tracks the maximum L1 norm of a residual row or a reconstructed
// row, not the sum of the norms along a path. Compute once for any
// number or width of changing dense right operands. O(m+k+nnz) time,
// O(m+k) workspace. Units saturates at 2^24+1.
func (l Left) PeakGrid() Grid {
	g, _ := l.rowBounds(false)
	return g
}

// In both-norm mode, a large L1 norm need not invalidate the
// L-infinity bound. Stop only if an individual coefficient is too large.
func (l Left) rowBounds(both bool) (Grid, uint64) {
	s := &l.data
	var g Grid
	var high int64
	if len(s.value) == 0 {
		return g, 0
	}
	for h, x := range s.value {
		g.step(x, h == 0)
	}
	// A depth-first traversal keeps one vector. Crossing a negative
	// edge only changes the sign of its coordinate system. On exit
	// undo integer deltas, including for files parsed from FMR1.
	v := coefficients{make([]int32, l.k), math.Ldexp(1, -g.Exponent), 0}
	first, next := make([]int32, l.m+1), make([]int32, l.m+1)
	for i, p := range s.parent {
		a := max(p, -p)
		next[i+1], first[a] = first[a], int32(i+1)
	}
	sign := int32(1)
	for id := first[0]; id != 0; {
		i := id - 1
		if s.parent[i] < 0 {
			sign = -sign
		}
		var residual int64
		for h := s.offset[i]; h < s.offset[id]; h++ {
			x, ok := v.toUnits(s.value[h])
			if !ok {
				return Grid{g.Exponent, over}, over
			}
			residual += abs32(x)
			v.change(s.index[h], sign*x)
			if both {
				high = max(high, abs32(x), abs32(v.v[s.index[h]]))
				if high >= over {
					return Grid{g.Exponent, over}, over
				}
			}
		}
		if !g.include(max(residual, v.norm)) && !both {
			return g, 0
		}
		if first[id] != 0 {
			id = first[id]
			continue
		}
		for id != 0 {
			i = id - 1
			for h := s.offset[i]; h < s.offset[id]; h++ {
				x, _ := v.toUnits(s.value[h])
				v.change(s.index[h], -sign*x)
			}
			p := s.parent[i]
			if p < 0 {
				sign = -sign
			}
			if next[id] != 0 {
				id = next[id]
				break
			}
			id = max(p, -p)
		}
	}
	return g, uint64(high)
}

// PeakGrid bounds the individual products, persistent state and
// intermediate results of Baseline.Mul and Baseline.MulHybrid. A
// correction only affects the current row. O(m+k+nnz) time and O(k)
// workspace. Units saturates at 2^24+1.
func (p *Baseline) PeakGrid() Grid {
	var g Grid
	if len(p.entries) == 0 {
		return g
	}
	for h, e := range p.entries {
		g.step(e.x, h == 0)
	}
	v := coefficients{make([]int32, p.k), math.Ldexp(1, -g.Exponent), 0}
	for i := range p.m {
		for _, e := range p.entries[p.offset[i]:p.split[i]] {
			x, ok := v.toUnits(e.x)
			if !ok {
				return Grid{g.Exponent, over}
			}
			v.change(e.j, x)
			if !g.include(max(v.norm, abs32(x))) {
				return g
			}
		}
		norm := v.norm
		for _, e := range p.entries[p.split[i]:p.offset[i+1]] {
			x, ok := v.toUnits(e.x)
			if !ok {
				return Grid{g.Exponent, over}
			}
			old := v.v[e.j]
			norm += abs32(old+x) - abs32(old)
			if !g.include(max(norm, abs32(x))) {
				return g
			}
		}
	}
	return g
}
