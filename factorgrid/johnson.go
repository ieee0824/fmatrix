package factorgrid

import "unsafe"

// Johnson is a fixed-weight subset layer found from a dense integer
// matrix. Its input and output may have different orders, scales,
// signs and numbers of copies. It owns all of its storage.
type Johnson struct {
	repair     bool
	method     JohnsonMethod
	rows, cols []place
	k, r, n    int
	q          uint64
	f          inclusion
	diag       []int64
}

// CompileJohnson recognizes A[i,j] = u[i] v[j] Q^(r-|X[i]∩Y[j]|)
// with nonzero integer scales, Q>=2 and X,Y covering all r-subsets
// of k points. It infers every parameter and checks every cell. The
// canonical orientation has 1<=r<=k/2. Time O(m*n) on fixed words.
func CompileJohnson(a []int64, m, n int) (*Johnson, error) {
	return CompileJohnsonMethod(a, m, n, SubsetSums)
}

// CompileJohnsonMethod applies method after recognition. The edge methods
// require base two and weight two. ThreeAnchors requires at least five points.
// ComplementPairs requires k=2r. PrunedPairs also needs r>=3.
// SplitPairs requires k=2r with r>=2. RedirectPairs requires k=2r,
// base two and r>=3.
func CompileJohnsonMethod(a []int64, m, n int, method JohnsonMethod) (*Johnson, error) {
	v, err := source(a, m, n)
	if err != nil {
		return nil, err
	}
	l, err := identifyLayer(v)
	if err != nil {
		return nil, err
	}
	if method.folded() && l.base != 2 {
		w := make([]int64, l.r+1)
		w[0] = 1
		for i := 1; i <= l.r; i++ {
			w[i] = w[i-1] * int64(l.base)
		}
		return profilePairs(l, w, method)
	}
	switch method {
	case SubsetSums:
		return inclusionPlan(l), nil
	case RedirectPairs:
		if l.base == 2 && l.k == 2*l.r && l.r >= 3 {
			return complementPlan(l, method), nil
		}
	case SplitPairs:
		if l.base == 2 && l.k == 2*l.r && l.r >= 2 {
			return complementPlan(l, method), nil
		}
	case PrunedPairs:
		if l.base == 2 && l.k == 2*l.r && l.r >= 3 {
			return complementPlan(l, method), nil
		}
	case ComplementPairs:
		if l.base == 2 && l.k == 2*l.r {
			return complementPlan(l, method), nil
		}
	case EdgeDegrees, TwoAnchors, ThreeAnchors:
		if l.r == 2 && l.base == 2 && (method != ThreeAnchors || l.k >= 5) {
			return &Johnson{method: method, rows: l.rows, cols: l.cols, k: l.k, r: l.r, n: l.at(l.k, l.r), q: l.base}, nil
		}
	}
	return nil, ErrLayerMethod
}

func inclusionPlan(l *layer) *Johnson {
	p := &Johnson{rows: l.rows, cols: l.cols, k: l.k, r: l.r, n: l.at(l.k, l.r), q: l.base,
		f: l.inclusion(), diag: make([]int64, l.r+1)}
	// The diagonal is Q^(r-t) (1-Q)^t. Absorb its global sign
	// (-1)^r in the row scales to make the largest layer free at Q=2.
	if p.r&1 != 0 {
		for i := range p.rows {
			p.rows[i].scale = -p.rows[i].scale
		}
	}
	for t := range p.diag {
		w := int64(1)
		for range p.r - t {
			w *= -int64(p.q)
		}
		for range t {
			w *= int64(p.q - 1)
		}
		p.diag[t] = w
	}
	return p
}

// GroundSize and Weight describe the recovered subset family.
func (p *Johnson) GroundSize() int { return p.k }
func (p *Johnson) Weight() int     { return p.r }

// Base returns the inferred power base, or zero for a profile from Radial.
func (p *Johnson) Base() uint64 { return p.q }
func (p *Johnson) WorkLen() int {
	if p.method.folded() {
		return 2 * p.f.size
	}
	if p.method != SubsetSums {
		return p.n + p.k
	}
	return p.f.size
}

func (p *Johnson) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) +
		uint64(cap(p.rows)+cap(p.cols))*uint64(unsafe.Sizeof(place{})) +
		uint64(cap(p.f.runs))*uint64(unsafe.Sizeof(inclusionRun{})) +
		uint64(cap(p.f.offset))*uint64(unsafe.Sizeof(int(0))) +
		uint64(cap(p.diag))*8
}

// Stats and TransposeStats count a single right side. Factors is
// zero because the kernel is not a sequence of product-grid axes.
// IndexBytes includes the run descriptors and layer offsets.
func (p *Johnson) Stats() Stats          { return p.stats(len(p.cols)) }
func (p *Johnson) TransposeStats() Stats { return p.stats(len(p.rows)) }
func (p *Johnson) indexBytes() int {
	return len(p.f.runs)*int(unsafe.Sizeof(inclusionRun{})) + len(p.f.offset)*int(unsafe.Sizeof(int(0)))
}
func (p *Johnson) stats(input int) Stats {
	if p.method.folded() && len(p.diag) > 0 {
		return p.weightedStats(input)
	}
	if p.method.folded() {
		return p.pairStats(input)
	}
	if p.method != SubsetSums {
		saved := mapEdgeSavings(p.method)
		return Stats{CoreRows: p.n, CoreCols: p.n, Multiplies: len(p.rows) + len(p.cols) + p.k,
			Additions: input - p.n + 4*p.n + p.k - saved}
	}
	low := p.f.size - p.n
	mult := len(p.rows) + len(p.cols) + low
	if p.q == 0 {
		mult = len(p.rows) + len(p.cols) + p.profileMultiplies()
	} else if p.q != 2 {
		mult += p.n
	}
	return Stats{CoreRows: p.n, CoreCols: p.n, Multiplies: mult,
		Additions: input - p.n + (2*(p.k-p.r)+1)*low, Coefficients: len(p.diag),
		IndexBytes: p.indexBytes()}
}

// Mul has the same row-major layout and wraparound contract as
// Matrix.Mul. WorkLen counts int64 elements and is independent of width.
func (p *Johnson) Mul(y, x []int64, width int, work []int64) error {
	return p.apply(y, x, width, work, false)
}
func (p *Johnson) MulTranspose(y, x []int64, width int, work []int64) error {
	return p.apply(y, x, width, work, true)
}
func (p *Johnson) apply(y, x []int64, width int, work []int64, tr bool) error {
	if p == nil || p.n == 0 || width <= 0 {
		return ErrShape
	}
	in, out := p.cols, p.rows
	if tr {
		in, out = out, in
	}
	if len(x)/width != len(in) || len(y)/width != len(out) || len(x)%width != 0 || len(y)%width != 0 {
		return ErrShape
	}
	if len(work) < p.WorkLen() {
		return ErrWork
	}
	for j := range width {
		for i := len(in) - 1; i >= 0; i-- {
			s := in[i]
			a := s.scale * x[i*width+j]
			if s.word < 0 {
				work[^s.word] += a
			} else {
				work[s.word] = a
			}
		}
		p.transform(work[:p.WorkLen()])
		for i, s := range out {
			y[i*width+j] = s.scale * work[s.index()]
		}
	}
	return nil
}

func (p *Johnson) transform(x []int64) {
	if p.method.folded() && len(p.diag) > 0 {
		p.weightedPairs(x)
		return
	}
	if p.method == SplitPairs || p.method == RedirectPairs {
		p.splitPairs(x)
		return
	}
	if p.method == PrunedPairs {
		p.prunedPairs(x)
		return
	}
	if p.method == ComplementPairs {
		p.pairs(x)
		return
	}
	if p.method != SubsetSums {
		p.edges(x)
		return
	}
	p.f.down(x)
	end := p.f.size
	for i, start := range p.f.offset {
		d := p.diag[i]
		if d != 1 {
			t := x[start:end]
			for j := range t {
				t[j] *= d
			}
		}
		end = start
	}
	p.f.up(x)
}
