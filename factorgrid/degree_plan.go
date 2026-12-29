package factorgrid

import (
	"math/bits"
	"slices"
	"unsafe"
)

// DegreePlan applies an intersection matrix using only the degrees
// whose binomial coefficients in its profile are nonzero. A pass can
// contain nonconsecutive degrees. Each pass reads its input once.
type DegreePlan struct {
	k, r, s, m, n, work int
	rows, cols          []place
	diag                []int64
	sizes               []int
	passes              []degreePass
	forward, reverse    Stats
}

type degreePass struct {
	mask     uint64
	row, col holeLayout
}

// CompileDegrees uses the same conventions as CompileBetween.
// It keeps only one pass even if several interior coefficients
// vanish. The zero matrix has no passes and needs no workspace.
func CompileDegrees(k, r, s int, weights []int64) (*DegreePlan, error) {
	return compileDegrees(k, r, s, weights, nil, nil)
}

func compileDegrees(k, r, s int, weights []int64, row, col []place) (*DegreePlan, error) {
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
	p := &DegreePlan{k: k, r: r, s: s, m: a.order, n: b.order, diag: slices.Clone(weights),
		sizes: make([]int, len(weights)), rows: streamGroups(row, a.order), cols: streamGroups(col, b.order)}
	slices.Reverse(p.diag)
	differences(p.diag)
	p.sizes[0] = 1
	var support uint64
	for t, d := range p.diag {
		if t > 0 {
			p.sizes[t], _ = nextCombination(p.sizes[t-1], k, t)
		}
		if d != 0 {
			support |= uint64(1) << t
		}
	}
	if support == 0 {
		return p.partition(nil)
	}
	return p.partition([]uint64{support})
}

// CompileDegrees keeps the recovered physical order and multipliers.
func (l *Layers) CompileDegrees() (*DegreePlan, error) {
	if l == nil {
		return nil, ErrShape
	}
	w := make([]int64, len(l.weights))
	for i, z := range l.weights {
		w[i] = int64(z)
	}
	return l.CompileDegreeProfile(w)
}

// CompileDegreeProfile reuses the recovered labels with new weights.
func (l *Layers) CompileDegreeProfile(w []int64) (*DegreePlan, error) {
	if l == nil {
		return nil, ErrShape
	}
	return compileDegrees(l.k, l.r, l.s, w, l.rows, l.cols)
}

func (p *DegreePlan) Rows() int             { return max(p.m, len(p.rows)) }
func (p *DegreePlan) Cols() int             { return max(p.n, len(p.cols)) }
func (p *DegreePlan) WorkLen() int          { return p.work }
func (p *DegreePlan) Stats() Stats          { return p.forward }
func (p *DegreePlan) TransposeStats() Stats { return p.reverse }

// Passes reports the requested degrees per pass. Bit i marks
// choose(t,i) in the profile, where t is intersection size.
func (p *DegreePlan) Passes() []uint64 {
	a := make([]uint64, len(p.passes))
	for i, b := range p.passes {
		a[i] = b.mask
	}
	return a
}

func (p *DegreePlan) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) + uint64(unsafe.Sizeof(degreePass{}))*uint64(cap(p.passes)) +
		uint64(unsafe.Sizeof(place{}))*uint64(cap(p.rows)+cap(p.cols)) +
		uint64(unsafe.Sizeof(int(0)))*uint64(cap(p.sizes)) + 8*uint64(cap(p.diag))
}

func chargeDegree(sum *int, x int) bool {
	if x < 0 || *sum > maxBandInt-x {
		return false
	}
	*sum += x
	return true
}

// Build a new immutable plan. Later partitions may reread physical
// copies, multiply all their scales and add to earlier results.
func (p *DegreePlan) partition(groups []uint64) (*DegreePlan, error) {
	q := *p
	q.work = 0
	q.passes = make([]degreePass, len(groups))
	base := Stats{CoreRows: p.m, CoreCols: p.n, Coefficients: len(p.diag), IndexBytes: len(p.sizes) * int(unsafe.Sizeof(int(0)))}
	q.forward, q.reverse = base, base
	var used uint64
	for i, g := range groups {
		if g == 0 || g&used != 0 || g>>len(p.diag) != 0 {
			return nil, ErrShape
		}
		used |= g
		a, ok := planHoleLayout(p.k, p.r, g, false)
		if !ok {
			return nil, ErrShape
		}
		b, ok := planHoleLayout(p.k, p.s, g, false)
		if !ok {
			return nil, ErrShape
		}
		q.passes[i] = degreePass{g, a, b}
		q.work = max(q.work, a.work(), b.work())
		if !chargeDegree(&q.forward.Multiplies, len(p.rows)+len(p.cols)) ||
			!chargeDegree(&q.forward.Additions, b.downAdds) ||
			!chargeDegree(&q.forward.Additions, a.upAdds) ||
			!chargeDegree(&q.forward.Additions, p.Cols()-p.n) ||
			!chargeDegree(&q.reverse.Additions, a.downAdds) ||
			!chargeDegree(&q.reverse.Additions, b.upAdds) ||
			!chargeDegree(&q.reverse.Additions, p.Rows()-p.m) {
			return nil, ErrShape
		}
		if i > 0 && (!chargeDegree(&q.forward.Additions, p.Rows()) || !chargeDegree(&q.reverse.Additions, p.Cols())) {
			return nil, ErrShape
		}
	}
	for j, c := range p.diag {
		if (c != 0) != (used>>j&1 != 0) {
			return nil, ErrShape
		}
		if c != 0 && c != 1 && !chargeDegree(&q.forward.Multiplies, p.sizes[j]) {
			return nil, ErrShape
		}
	}
	q.reverse.Multiplies = q.forward.Multiplies
	return &q, nil
}

func (p *DegreePlan) scale(v []int64, mask uint64) {
	for mask != 0 {
		j := bits.Len64(mask) - 1
		mask ^= uint64(1) << j
		part := v[:p.sizes[j]]
		if x := p.diag[j]; x != 1 {
			for i := range part {
				part[i] *= x
			}
		}
		v = v[len(part):]
	}
}

// InPlaceWorkLen counts words when the same square operand is used
// for input and output. Multiple passes need to preserve one column.
func (p *DegreePlan) InPlaceWorkLen() int {
	if len(p.passes) > 1 {
		return p.work + p.Cols()
	}
	return p.work
}

// Mul multiplies row-major right sides, wrapping modulo 2^64.
// Work must be disjoint from input and output. Partial overlap
// of input and output is unsupported. For identical x
// and y, Rows must equal Cols and InPlaceWorkLen applies.
func (p *DegreePlan) Mul(y, x []int64, width int, work []int64) error {
	return p.apply(y, x, width, work, false)
}

// MulTranspose has the same storage requirements as Mul.
func (p *DegreePlan) MulTranspose(y, x []int64, width int, work []int64) error {
	return p.apply(y, x, width, work, true)
}

func (p *DegreePlan) apply(y, x []int64, width int, work []int64, tr bool) error {
	if p == nil || p.m == 0 || width < 1 {
		return ErrShape
	}
	m, n := p.Rows(), p.Cols()
	src, dst := p.cols, p.rows
	if tr {
		m, n, src, dst = n, m, dst, src
	}
	if len(x)/width != n || len(x)%width != 0 || len(y)/width != m || len(y)%width != 0 {
		return ErrShape
	}
	if len(work) < p.work {
		return ErrWork
	}
	same := &x[0] == &y[0]
	if same && m != n {
		return ErrShape
	}
	if len(p.passes) == 0 {
		clear(y)
		return nil
	}
	if same && len(work) < p.InPlaceWorkLen() {
		return ErrWork
	}
	for j := range width {
		a := bandStream{data: x, width: width, col: j, groups: src}
		b := bandStream{data: y, width: width, col: j, groups: dst}
		if same && len(p.passes) > 1 {
			a.data, a.width, a.col = work[p.work:p.work+n], 1, 0
			for i := range n {
				a.data[i] = x[i*width+j]
			}
		}
		for i, pass := range p.passes {
			down, up := pass.col, pass.row
			if tr {
				down, up = up, down
			}
			down.apply(&a, work, false)
			p.scale(work[:down.values], pass.mask)
			b.accumulate = i > 0
			up.apply(&b, work, true)
		}
	}
	return nil
}
