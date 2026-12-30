package orbit

import "unsafe"

// BlindStats describes the selected schedule. Pivot is the index t of
// the contrast between ordered columns t-1 and t. GroupTerms and
// CellTerms count corrections before adjacent terms are combined.
// Dense means the input or the measured operation count led to an
// uncompressed plan. No assumptions on the matrix affect correctness.
type BlindStats struct {
	Dense, Polynomial, Progression      bool
	Pivot, Groups, Depth, Rejected      int
	GroupTerms, CellTerms, InitialEdits int
	Pairs, NonUnit                      int
}

type blindAB struct{ a, b int64 }
type blindGroup struct {
	u   int64
	end int32
}
type blindBlock struct {
	mult     int64
	dst, end int32
}

// BlindPlan owns a row-major matrix or an exact program recovered
// from it. Concurrent calls may share a plan but not output or scratch.
type BlindPlan struct {
	m, n                int
	stat                BlindStats
	dense               []int64
	order, rows         []int32 // signed 1-based columns, 0-based physical rows
	neg                 []bool
	groups              []blindGroup
	coeff               []blindAB
	first               []int64
	a, b, initial, step int64
	blocks              []blindBlock
	refs                []int32 // signed 1-based references to [suffix, input]
	groupEnd            int
}

func (p *BlindPlan) Rows() int         { return p.m }
func (p *BlindPlan) Cols() int         { return p.n }
func (p *BlindPlan) Stats() BlindStats { return p.stat }

// RetainedBytes includes the plan and capacities of all owned slices.
// The caller's arrays and compilation scratch are excluded.
func (p *BlindPlan) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) +
		8*uint64(cap(p.dense)+cap(p.first)) +
		4*uint64(cap(p.order)+cap(p.rows)+cap(p.refs)) +
		uint64(unsafe.Sizeof(false))*uint64(cap(p.neg)) +
		uint64(unsafe.Sizeof(blindGroup{}))*uint64(cap(p.groups)) +
		uint64(unsafe.Sizeof(blindAB{}))*uint64(cap(p.coeff)) +
		uint64(unsafe.Sizeof(blindBlock{}))*uint64(cap(p.blocks))
}

// Operations reports products and additions per RHS, counting actual
// dot product updates from zero. Copies, address arithmetic and unary
// sign changes are free. Residual blocks explicitly skip unit products.
func (p *BlindPlan) Operations() (products, adds int) {
	m, n, g := p.m, p.n, len(p.groups)
	switch {
	case p.stat.Dense:
		return m * n, m * n
	case p.stat.Progression:
		products, adds = 6, 3*n+m-4
	case p.stat.Polynomial:
		products, adds = m+3, 3*n+g-6+m
	default:
		products = 2*(n-1) + m + g
		adds = products + n - 1
	}
	return products + p.stat.NonUnit, adds + len(p.refs)
}

// CompileBlind reads only the m by n row-major matrix and a proposed
// upper bound on corrupted cells per column. This bound guides ordering.
// Incorrect bounds, nonmonotone data and outliers never change the exact
// product modulo 2^64. Unsupported estimates use a dense copy.
func CompileBlind(a []int64, m, n, maxDamage int) (*BlindPlan, error) {
	if !valid(m, n) || len(a) != m*n || maxDamage < 0 {
		return nil, ErrShape
	}
	if m >= 3 && n >= 2 && maxDamage <= (m-1)/4 {
		p := &BlindPlan{m: m, n: n}
		if p.recover(a, maxDamage) {
			prod, add := p.Operations()
			if prod+add < 2*m*n {
				return p, nil
			}
		}
	}
	p := &BlindPlan{m: m, n: n, dense: make([]int64, len(a))}
	p.stat.Dense = true
	copy(p.dense, a)
	return p, nil
}

func (p *BlindPlan) recover(a []int64, e int) bool {
	d := p.differences(a, e)
	if d == nil {
		return false
	}
	classes := p.coordinates(d)
	if classes == nil {
		return false
	}
	classes = p.refine(d, classes)
	p.stat.Groups = len(classes)
	p.groups = make([]blindGroup, len(classes))
	p.rows = make([]int32, 0, p.m)
	p.first = append([]int64(nil), d[:p.m]...)
	for c, group := range classes {
		for _, r := range group.rows {
			p.rows = append(p.rows, int32(r))
		}
		p.groups[c] = blindGroup{group.u, int32(len(p.rows))}
	}
	p.detectPolynomial()
	p.schedule(d, classes)
	return true
}
