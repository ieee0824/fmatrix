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
	if denseSample(a, m, k, false) || !promising(a, b, m, k, n) {
		return nil, false
	}
	l, ok := TryLeft(a, m, k, int64(len(a))/8)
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

// Probe matching inner coordinates. The target K/(m*n) is a sum
// of per-coordinate products of change rates, not a product of their
// marginal averages. Use separate row and column grids for Gram inputs.
// The deterministic grid can miss localized structure. It is only a
// shortcut for declining a plan; every accepted plan is checked in full.
func promising(a, b []float32, m, k, n int) bool {
	if m < 9 || k < 16 {
		return true
	}
	const samples = 16
	axes := min(32, k)
	var rows [samples]int
	var cols [samples]int
	for r := range samples {
		rows[r] = (1 + int(int64(r)*int64(m-2)/(samples-1))) * k
		cols[r] = 1 + int(int64(2*r+1)*int64(n-1)/(2*samples))
	}
	var left, perOutput float64
	for h := range axes {
		t := int(int64(h) * int64(k-1) / int64(axes-1))
		u := 0
		for _, row := range rows {
			if a[row+t] != a[row-k+t] {
				u++
			}
		}
		ex := float64(u) * float64(m-1) / samples
		if a[t] != 0 {
			ex++
		}
		left += ex
		if left > float64(axes)*float64(m)/8 {
			return false
		}
		if n > 1 && ex > 0 {
			v := 0
			for _, j := range cols {
				if b[t*n+j] != b[t*n+j-1] {
					v++
				}
			}
			fx := float64(v) * float64(n-1) / samples
			if b[t*n] != 0 {
				fx++
			}
			perOutput += ex * fx
		}
	}
	if left*64 <= float64(axes)*float64(m) {
		return true
	}
	return n > 1 && 4*perOutput*float64(k) <= float64(axes)*float64(m)*float64(n)
}

// Both reports whether both inputs were compressed.
func (p *Product) Both() bool { return p.pair != nil }

// Plan returns the immutable two-sided plan for serialization, streaming
// or sharing individual operands. It is nil for a one-sided product.
func (p *Product) Plan() *Plan { return p.pair }

func (p *Product) Grid() Grid { return p.grid }
func (p *Product) ScratchWords() int {
	if p.Both() {
		return p.pair.MergeWords()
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
		z := p.pair.Stats()
		z.ScratchBytes = 8 * int64(p.pair.MergeWords())
		return z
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
		p.pair.MulMerged(c, scratch)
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
