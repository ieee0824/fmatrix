package factorgrid

import (
	"slices"
	"unsafe"
)

// Banded applies an intersection kernel from one contiguous band of
// degrees. Inputs are read once and outputs written once. Retained
// storage for unlabelled layers is linear in min(r,s).
type Banded struct {
	row, col   degreeBand
	rows, cols []place
	diag       []int64
	sizes      []int
}

// CompileBanded takes the same labels and deficit-ordered weights
// as CompileBetween. The two sides only meet at the nonzero binomial
// coefficients and any intervening degrees.
func CompileBanded(k, r, s int, weights []int64) (*Banded, error) {
	if min(r, s) != len(weights)-1 {
		return nil, ErrShape
	}
	a, ok := planBand(k, r, 0, 0)
	if !ok {
		return nil, ErrShape
	}
	b, ok := planBand(k, s, 0, 0)
	if !ok {
		return nil, ErrShape
	}
	p := &Banded{row: a, col: b, diag: slices.Clone(weights)}
	slices.Reverse(p.diag)
	differences(p.diag)
	lo, hi := 0, len(p.diag)-1
	for lo <= hi && p.diag[lo] == 0 {
		lo++
	}
	if lo > hi {
		return p, nil
	}
	for p.diag[hi] == 0 {
		hi--
	}
	if !p.selectBand(lo, hi) {
		return nil, ErrShape
	}
	return p, nil
}

func (p *Banded) selectBand(lo, hi int) bool {
	var ok bool
	p.row, ok = planBand(p.row.k, p.row.weight, lo, hi)
	if !ok {
		return false
	}
	p.col, ok = planBand(p.col.k, p.col.weight, lo, hi)
	if !ok {
		return false
	}
	p.sizes = make([]int, hi-lo+1)
	c := 1
	for t := 0; t <= hi; t++ {
		if t > 0 {
			c, _ = nextCombination(c, p.row.k, t)
		}
		if t >= lo {
			p.sizes[t-lo] = c
		}
	}
	return p.fits()
}

// CompileBanded uses the recovered orientation, scales and profile.
func (l *Layers) CompileBanded() (*Banded, error) {
	if l == nil {
		return nil, ErrShape
	}
	w := make([]int64, len(l.weights))
	for i, a := range l.weights {
		w[i] = int64(a)
	}
	return l.CompileBandedProfile(w)
}

// CompileBandedProfile replaces the profile while preserving the
// physical ordering, copies, and scale convention of l.
func (l *Layers) CompileBandedProfile(w []int64) (*Banded, error) {
	if l == nil {
		return nil, ErrShape
	}
	p, e := CompileBanded(l.k, l.r, l.s, w)
	if e != nil {
		return nil, e
	}
	p.rows = streamGroups(l.rows, p.row.order)
	p.cols = streamGroups(l.cols, p.col.order)
	if !p.fits() {
		return nil, ErrShape
	}
	return p, nil
}

func (p *Banded) Rows() int { return max(len(p.rows), p.row.order) }
func (p *Banded) Cols() int { return max(len(p.cols), p.col.order) }
func (p *Banded) WorkLen() int {
	if len(p.sizes) == 0 {
		return 0
	}
	return max(p.row.work(), p.col.work())
}
func (p *Banded) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) + 8*uint64(cap(p.diag)) +
		uint64(unsafe.Sizeof(int(0)))*uint64(cap(p.sizes)) +
		uint64(unsafe.Sizeof(place{}))*uint64(cap(p.rows)+cap(p.cols))
}
func (p *Banded) fits() bool {
	if len(p.sizes) == 0 {
		return true
	}
	a, b := p.row, p.col
	return a.downAdds <= maxBandInt-b.upAdds-(p.Rows()-a.order) &&
		b.downAdds <= maxBandInt-a.upAdds-(p.Cols()-b.order) &&
		len(p.rows) <= maxBandInt-len(p.cols)-a.values
}
func (p *Banded) Stats() Stats          { return p.stats(false) }
func (p *Banded) TransposeStats() Stats { return p.stats(true) }
func (p *Banded) stats(tr bool) Stats {
	s := Stats{CoreRows: p.row.order, CoreCols: p.col.order, Coefficients: len(p.diag),
		IndexBytes: int(unsafe.Sizeof(int(0))) * len(p.sizes)}
	if len(p.sizes) == 0 {
		return s
	}
	s.Multiplies = len(p.rows) + len(p.cols)
	for i, count := range p.sizes {
		if d := p.diag[p.row.lo+i]; d != 0 && d != 1 {
			s.Multiplies += count
		}
	}
	in, out, n := p.col, p.row, p.Cols()
	if tr {
		in, out, n = out, in, p.Rows()
	}
	s.Additions = in.downAdds + out.upAdds + (n - in.order)
	return s
}
func (p *Banded) scale(v []int64) {
	for i := len(p.sizes) - 1; i >= 0; i-- {
		a := v[:p.sizes[i]]
		v = v[len(a):]
		switch d := p.diag[p.row.lo+i]; d {
		case 0:
			clear(a)
		case 1:
		default:
			for j := range a {
				a[j] *= d
			}
		}
	}
}

// Mul applies to row-major right sides. Work must not overlap x or y.
// Partial overlap of inputs and outputs is unsupported.
// When Rows equals Cols, x and y can be identical. All sums, products
// and binomial differences wrap in the same way as Matrix.Mul.
func (p *Banded) Mul(y, x []int64, width int, work []int64) error {
	return p.apply(y, x, width, work, false)
}

// MulTranspose applies the transposed matrix with the same workspace.
func (p *Banded) MulTranspose(y, x []int64, width int, work []int64) error {
	return p.apply(y, x, width, work, true)
}

func (p *Banded) apply(y, x []int64, width int, work []int64, tr bool) error {
	if p == nil || p.row.order == 0 || width < 1 {
		return ErrShape
	}
	in, out, n, m := p.col, p.row, p.Cols(), p.Rows()
	src, dst := p.cols, p.rows
	if tr {
		in, out, n, m, src, dst = out, in, m, n, dst, src
	}
	if len(x)/width != n || len(x)%width != 0 || len(y)/width != m || len(y)%width != 0 {
		return ErrShape
	}
	if len(work) < p.WorkLen() {
		return ErrWork
	}
	if len(p.sizes) == 0 {
		clear(y)
		return nil
	}
	for j := range width {
		a := bandStream{data: x, width: width, col: j, groups: src}
		b := bandStream{data: y, width: width, col: j, groups: dst}
		in.apply(&a, work, false)
		p.scale(work[:in.values])
		out.apply(&b, work, true)
	}
	return nil
}
