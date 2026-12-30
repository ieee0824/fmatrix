package factorgrid

import "unsafe"

// TernarySweep applies every nonzero function F(t) with values
// -1,0,1 to one input, keeping one of F and -F. Each matrix has
// entries F(|X intersect Y|) for r-subsets of the same k points.
// Profile i is specified by the balanced ternary digits of i+1,
// starting at t=0. Its highest nonzero value is always positive.
type TernarySweep struct {
	moments
	count, workSize, additionCount int
	central                        bool
}

// CompileTernarySweep prepares no table of profiles or permutations.
// The output stack is usually much larger than a single column.
// Use Visit to avoid storing all the answers at once.
func CompileTernarySweep(k, r int) (*TernarySweep, error) {
	a, ok := planMoments(k, r, r-1)
	if !ok {
		return nil, ErrShape
	}
	n := a.down.order
	count := 1
	for range r {
		if count > (maxBandWords-1)/3 {
			return nil, ErrShape
		}
		count = count*3 + 1
	}
	if count > maxBandInt/n || r > maxBandWords/n {
		return nil, ErrShape
	}
	central := k == 2*r
	rows := n
	inverse := r * (r + 1) / 2
	buffers := 1
	if central {
		// The other row is a signed permutation of this one.
		// H_0 is the input corresponding to the complement.
		rows /= 2
		inverse--
		buffers++
	}
	if count > (maxBandWords-2*r-1)/buffers {
		return nil, ErrShape
	}
	tail := max(a.work, buffers*count+2*r+1)
	if r*n > maxBandWords-tail {
		return nil, ErrShape
	}
	perRow := inverse + count - (2*r + 1)
	if perRow > (maxBandInt-a.adds)/rows {
		return nil, ErrShape
	}
	return &TernarySweep{a, count, r*n + tail, a.adds + perRow*rows, central}, nil
}

func (p *TernarySweep) Order() int    { return p.down.order }
func (p *TernarySweep) Profiles() int { return p.count }
func (p *TernarySweep) Rows() int     { return p.count * p.Order() }
func (p *TernarySweep) Cols() int     { return p.Order() }
func (p *TernarySweep) WorkLen() int  { return p.workSize }
func (p *TernarySweep) Stats() Stats {
	return Stats{
		CoreRows: p.Rows(), CoreCols: p.Cols(), Additions: p.additionCount}
}
func (p *TernarySweep) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) + uint64(cap(p.single))*uint64(unsafe.Sizeof(degreeBand{}))
}

// Profile returns F in order of increasing intersection size t.
// Reverse it before passing it to CompileIntersection, which uses
// distance r-t as its index.
func (p *TernarySweep) Profile(i int) ([]int64, error) {
	if p == nil || i < 0 || i >= p.count {
		return nil, ErrShape
	}
	f := make([]int64, p.down.weight+1)
	ternaryProfile(i, f)
	return f, nil
}

// Visit evaluates one input column. For each label i, row[c] is
// the output at that label for profile c. Rows are in colex order,
// except at k=2r, where each row is followed by its complement.
// row is borrowed until emit returns. x and work must be disjoint.
func (p *TernarySweep) Visit(x, work []int64, emit func(i int, row []int64)) error {
	if p == nil || p.count == 0 || len(x) != p.Order() || emit == nil {
		return ErrShape
	}
	if len(work) < p.workSize {
		return ErrWork
	}
	p.visit(x, 1, 0, work, emit)
	return nil
}

// Mul writes a vertical stack of all profiles. Each block consists
// of Order rows with width columns. x, y and work must be disjoint.
// Both methods use int64 arithmetic wrapping modulo 2^64.
func (p *TernarySweep) Mul(y, x []int64, width int, work []int64) error {
	if p == nil || p.count == 0 || width < 1 || len(x)/width != p.Cols() || len(x)%width != 0 ||
		len(y)/width != p.Rows() || len(y)%width != 0 {
		return ErrShape
	}
	if len(work) < p.workSize {
		return ErrWork
	}
	for col := range width {
		p.visit(x, width, col, work, func(i int, row []int64) {
			at := i*width + col
			for c, v := range row {
				y[c*len(x)+at] = v
			}
		})
	}
	return nil
}

func (p *TernarySweep) visit(x []int64, width, col int, work []int64, emit func(int, []int64)) {
	m, r, n := p.Order(), p.down.weight, p.count
	a, w := work[:m*r], work[m*r:]
	src := bandStream{data: x, width: width, col: col}
	p.expandSource(a, 1, 0, nil, w, &src)
	t, suffix := w[:r+1], w[r+1:2*r+1]
	row := w[2*r+1 : 2*r+1+n : 2*r+1+n]
	rows := m
	if p.central {
		rows /= 2
	}
	for i := range rows {
		for j := range r {
			t[j] = a[j*m+i]
		}
		t[r] = x[i*width+col]
		var twin int64
		if p.central {
			twin = x[(m-1-i)*width+col]
		}
		ternaryRow(row, t, suffix, p.central, twin)
		if !p.central {
			emit(i, row)
			continue
		}
		// Complementation reverses colex order at equal weights.
		// Fill both buffers before calling out, even if emit mutates one.
		at := 2*r + 1 + n
		other := w[at : at+n : at+n]
		reflectTernary(other, row)
		emit(i, row)
		emit(m-1-i, other)
	}
}
