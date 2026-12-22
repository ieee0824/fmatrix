package residual

import "math"

// Product is the result of a successful TryExact call. It stores either
// a pair of compressed inputs, or a compressed left input and an immutable
// view of the original right input.
type Product struct {
	pair *Plan
	left Left
	b    []float32
	n    int
	grid Grid
}

// TryExact selects a sufficiently sparse path with a proof that all
// output arithmetic is exact. On failure it returns nil, false so the
// caller can use its usual dense multiplication. It is a conservative
// heuristic; it may decline useful inputs. It never estimates elapsed time.
//
// The caller must keep b unchanged when Both reports false. Neither a
// nor b is retained for a two-sided product. Negative zeros and nonfinite
// values are declined. The proof assumes gradual underflow.
func TryExact(a, b []float32, m, k, n int) (*Product, bool) {
	if !size(m, k) || !size(k, n) || !size(m, n) || len(a) != m*k || len(b) != k*n {
		panic(ErrShape)
	}
	if !promising(a, b, m, k, n) {
		return nil, false
	}
	l, ok := TryLeft(a, m, k, 0)
	if !ok {
		return nil, false
	}
	denseBytes := 4 * (int64(len(a)) + int64(len(b)))
	if n > 1 && !denseSample(b, k, n, true) {
		limit := (int64(len(a))+int64(len(b)))/8 - int64(l.Nonzeros())
		if r, ok := scan(b, k, n, true, limit); ok {
			q := assemble(l.data, r, m, k, n)
			if q.RetainedBytes() < denseBytes && q.Stats().Products <= max(int64(m)*int64(n)/4, int64(m)+int64(k)+int64(n)) {
				if g := q.ProductGrid(); g.Exact() {
					return &Product{pair: q, n: n, grid: g}, true
				}
			}
		}
	}
	// A dense update pays for all n columns on every nonzero. Require a
	// larger saving in scalar products than on the fully compressed path.
	if int64(l.Nonzeros())*64 > int64(len(a)) || l.RetainedBytes() >= 4*int64(len(a)) {
		return nil, false
	}
	g, ok := l.denseGrid(b, n)
	if !ok {
		return nil, false
	}
	return &Product{left: l, n: n, b: b, grid: g}, true
}

// Estimate the density of adjacent changes in up to 32 strips of 16
// elements. The product of the two fractions estimates K/(m*k*n)
// under independence. The actual dot product of counts can be quite
// different. Use the estimate only for an early decline.
func promising(a, b []float32, m, k, n int) bool {
	if m < 9 || k < 16 {
		return true
	}
	rate := func(x []float32, rows, width, stride, step, first int) float64 {
		groups := min(32, rows)
		changed := 0
		for g := range groups {
			r := int(int64(g) * int64(rows-1) / int64(groups-1))
			j := int(int64((g*13)%32) * int64(width-16) / 31)
			origin := first + r*stride + j
			for i := range 16 {
				if x[origin+i] != x[origin+i-step] {
					changed++
				}
			}
			if changed > groups*2 {
				return 1
			}
		}
		return float64(changed) / float64(16*groups)
	}
	alpha := rate(a, m-1, k, k, k, k)
	if alpha > 0.125 {
		return false
	}
	if alpha <= 1.0/64 || n <= 16 {
		return true
	}
	beta := rate(b, k, n-1, n, 1, 1)
	return alpha*beta*float64(k) <= 0.25
}

// Both reports whether both inputs were compressed.
func (p *Product) Both() bool { return p.pair != nil }
func (p *Product) Grid() Grid { return p.grid }
func (p *Product) ScratchWords() int {
	if p.Both() {
		return p.pair.ScratchWords()
	}
	return 0
}
func (p *Product) RetainedBytes() int64 {
	if p.Both() {
		return p.pair.RetainedBytes()
	}
	return p.left.RetainedBytes() + 4*int64(len(p.b))
}
func (p *Product) Stats() Stats {
	if p.Both() {
		return p.pair.Stats()
	}
	l, n := p.left, p.n
	var links int
	for _, v := range l.data.parent {
		if v != 0 {
			links++
		}
	}
	return Stats{M: l.m, K: l.k, N: n, LeftNNZ: l.Nonzeros(), RightNNZ: len(p.b),
		RowLinks: links, Products: int64(l.Nonzeros()) * int64(n), RestoreAdds: int64(links) * int64(n),
		LeftBytes: l.Bytes(), RightBytes: 4 * int64(len(p.b))}
}

// Mul overwrites c. It requires ScratchWords uint64s. For one-sided
// products, c must be disjoint from the retained dense right input.
func (p *Product) Mul(c []float32, scratch []uint64) {
	if p.Both() {
		p.pair.MulRuns(c, scratch)
	} else {
		p.left.Mul(c, p.b, p.n)
	}
}

// When columns are independent, at most one value per row of B
// contributes to a given output. Its maximum magnitude therefore
// suffices. The first test is an inexpensive bound for byte-sized
// integers. The second uses a separate binary grid per inner position.
func (l Left) denseGrid(b []float32, n int) (Grid, bool) {
	small := true
	var high float32
	for _, x := range b {
		u := math.Float32bits(x)
		if u&0x7fffffff > math.Float32bits(127) || u != math.Float32bits(float32(int32(x))) {
			small = false
			break
		}
		high = max(high, math.Float32frombits(u&0x7fffffff))
	}
	if small {
		var g Grid
		for _, v := range l.data.value {
			g.term(v)
		}
		g.Units = min(uint64(over), g.Units*uint64(high))
		if g.Exact() {
			return g, true
		}
	}
	mass := make([]Grid, l.k)
	for i, t := range l.data.index {
		mass[t].term(l.data.value[i])
	}
	var total Grid
	for t, x := range mass {
		var y Grid
		for _, v := range b[t*n : (t+1)*n] {
			u := math.Float32bits(v)
			if u == 1<<31 || u&0x7fffffff >= 0x7f800000 {
				return Grid{}, false
			}
			if v == 0 || x.Units == 0 {
				continue
			}
			var z Grid
			z.term(v)
			if y.Units == 0 {
				y = z
				continue
			}
			low := min(y.Exponent, z.Exponent)
			y.Units = max(shift(y.Units, y.Exponent-low), shift(z.Units, z.Exponent-low))
			y.Exponent = low
		}
		total.add(x.Units*y.Units, x.Exponent+y.Exponent)
		if !total.Exact() {
			return Grid{}, false
		}
	}
	return total, true
}
