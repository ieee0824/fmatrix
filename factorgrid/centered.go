package factorgrid

import (
	"errors"
	"math/bits"
	"unsafe"
)

// ErrCenterLimit reports an exceeded compilation budget. No partial
// program is returned. Try a different method, center or budget.
var ErrCenterLimit = errors.New("factorgrid: centered plan exceeds compilation limit")

// CenterLimits caps work done by the compiler. A zero field defaults to
// 1<<20. Positive fields above the platform limit are invalid. Visits
// counts physical labels plus intermediate records specific to the chosen
// construction. Gates limits expressions before removal of dead code.
// Neither field measures bytes or predicts the speed of the result.
type CenterLimits struct{ Visits, Gates int }

// Centered is an immutable signed integer program with one execution
// stream for the matrix and its transpose. No labels are retained.
type Centered struct {
	cutPrice            uint64
	program             linearProgram
	m, n, visits, gates int
}

func (p *Centered) Rows() int    { return len(p.program.out) }
func (p *Centered) Cols() int    { return len(p.program.in) }
func (p *Centered) WorkLen() int { return p.program.work }
func (p *Centered) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) + p.program.payload()
}

// Compiled reports the construction counts including discarded expressions.
func (p *Centered) Compiled() CenterLimits { return CenterLimits{p.visits, p.gates} }
func (p *Centered) Stats() Stats           { return p.stats(false) }
func (p *Centered) TransposeStats() Stats  { return p.stats(true) }
func (p *Centered) stats(tr bool) Stats {
	s := p.program.stats(tr)
	s.CoreRows, s.CoreCols = p.m, p.n
	return s
}

// Mul evaluates y=A*x with row-major inputs and width independent
// vectors. Use WorkLen disjoint words. For square matrices y and x may
// coincide exactly. Other overlap is unsupported. Integer arithmetic
// wraps modulo 2^64.
func (p *Centered) Mul(y, x []int64, width int, w []int64) error {
	return p.apply(y, x, width, w, false)
}

// MulTranspose evaluates y=A^T*x with the same storage rules as Mul.
func (p *Centered) MulTranspose(y, x []int64, width int, w []int64) error {
	return p.apply(y, x, width, w, true)
}
func (p *Centered) apply(y, x []int64, width int, w []int64, tr bool) error {
	if p == nil || p.m == 0 || p.n == 0 || len(y) == 0 || len(x) == 0 {
		return ErrShape
	}
	if len(x) != len(y) && &x[0] == &y[0] {
		return ErrShape
	}
	return p.program.apply(y, x, width, w, tr)
}

type centerLabel struct {
	mask   uint64 // difference from the center, possibly projected
	offset int    // full unilateral change, including omitted coordinates
	value  wire
}

func centerSupport(z []centerLabel) uint64 {
	var s uint64
	for _, v := range z {
		s |= v.mask
	}
	return s
}

type centerCompiler struct {
	linearBuilder
	delta          centerDelta
	p, q           uint64
	rows, cols     []centerLabel
	output         []int
	visits, budget int
}

func (c *centerCompiler) spend(count uint64) bool {
	if c.full || count > uint64(c.budget-c.visits) {
		c.full = true
		return false
	}
	c.visits += int(count)
	return true
}

// Partition by projected mask and full offset. Each group gets one
// representative. Return physical-index -> group-index for the scatter.
func centerGroups(z []centerLabel, mask uint64) ([]centerLabel, []int) {
	order := linearOrder(len(z), func(i int) uint64 { return z[i].mask & mask })
	ids := make([]int, len(z))
	groups := make([]centerLabel, 0, len(z))
	var at [129]int
	for len(order) > 0 {
		x := z[order[0]].mask & mask
		start := len(groups)
		for len(order) > 0 && z[order[0]].mask&mask == x {
			i := order[0]
			order = order[1:]
			a := z[i].offset
			if at[a+64] == 0 {
				groups = append(groups, centerLabel{mask: x, offset: a})
				at[a+64] = len(groups)
			}
			ids[i] = at[a+64] - 1
		}
		for _, g := range groups[start:] {
			at[g.offset+64] = 0
		}
	}
	return groups, ids
}

func (b *linearBuilder) centerSum(out, in []centerLabel, index []int) {
	for i, k := range index {
		out[k].value = b.add(out[k].value, in[i].value)
	}
}
func (b *linearBuilder) centerScatter(out, in []centerLabel, index []int) {
	for i, k := range index {
		out[i].value = b.add(out[i].value, in[k].value)
	}
}

func startCenter(rows, cols []uint64, p, q uint64, profile []int64, limits CenterLimits) (*centerCompiler, error) {
	if len(rows) == 0 || len(cols) == 0 || len(profile) == 0 || len(profile) > 65 ||
		min(limits.Visits, limits.Gates) < 0 || max(limits.Visits, limits.Gates) > linearMax {
		return nil, ErrShape
	}
	if limits.Visits == 0 {
		limits.Visits = 1 << 20
	}
	if limits.Gates == 0 {
		limits.Gates = 1 << 20
	}
	c := &centerCompiler{p: p, q: q, budget: limits.Visits, linearBuilder: linearBuilder{inputs: len(cols), limit: limits.Gates}}
	if !c.spend(uint64(len(rows)) + uint64(len(cols))) {
		return nil, ErrCenterLimit
	}
	pop := bits.OnesCount64
	base, d := pop(p&q), 0
	side := func(labels []uint64, t, u uint64, columns bool) ([]centerLabel, []int) {
		a := make([]centerLabel, len(labels))
		for i, x := range labels {
			a[i] = centerLabel{mask: x ^ t, offset: pop(x&u) - base}
			if columns {
				a[i].value = wire(i + 1)
			}
			d = max(d, pop(x^t))
		}
		g, index := centerGroups(a, ^uint64(0))
		if columns {
			c.centerSum(g, a, index)
		}
		return g, index
	}
	c.rows, c.output = side(rows, p, q, false)
	c.cols, _ = side(cols, q, p, true)
	if c.full {
		return nil, ErrCenterLimit
	}
	c.delta = makeCenterDelta(base, d, profile)
	return c, nil
}

// CenterMethod specifies how to compile a known pair of label lists.
type CenterMethod uint8

const (
	// CenterDirect visits all distinct pairs after combining exact copies.
	CenterDirect CenterMethod = iota
	// CenterHistogram groups projected pairs by intersection count per row.
	CenterHistogram
	// CenterPostings visits offset pairs, column list entries and list hits.
	CenterPostings
	// CenterExpand visits each subset of each projected label once.
	CenterExpand
	// CenterBuckets visits each raw subset and each directly closed pair per band.
	CenterBuckets
	// CenterCut minimizes a fixed-order binary expansion cost. It counts
	// the input groups at each visited node, incident groups along skip
	// paths (including reconstruction) and the terminal group pairs.
	CenterCut
	// CenterBundle first coalesces simultaneous flips, dropping zero
	// net shifts. The remaining positions use the CenterCut objective.
	CenterBundle
	// CenterPrefix aggregates equal suffix and partial-count states
	// in increasing bit order. Each visited input state costs one visit.
	CenterPrefix
	// CenterNewton also uses a finite Newton series on attainable
	// indices. A constant-difference leaf costs one coefficient visit.
	CenterNewton
	// CenterGuided orders the full residual coordinates by a deterministic
	// multilevel potential, then uses CenterCut. Each unprojected subset
	// appearance adds a visit before the cut search.
	CenterGuided
	// CenterQuotient refines the prefix states by the values remaining
	// on each row branch. Each reachable incoming state costs one visit.
	CenterQuotient
	// CenterRegroup repeats CenterBundle at every take branch.
	CenterRegroup
)

// CompileCentered builds A[i,j] = profile[popcount(rows[i] & cols[j])].
// Each nonempty side is an arbitrary sequence of 64-bit labels. The
// nonempty profile has at most 65 entries and is extended by zero.
// Row center p and column center q affect only the representation.
// The compiled program does not retain or modify any caller slices.
func CompileCentered(rows, cols []uint64, p, q uint64, profile []int64, method CenterMethod, limits CenterLimits) (*Centered, error) {
	c, err := startCenter(rows, cols, p, q, profile, limits)
	if err != nil {
		return nil, err
	}
	switch method {
	case CenterHistogram:
		c.project(c.histogram)
	case CenterPostings:
		c.project(c.postings)
	case CenterExpand:
		c.project(c.expand)
	case CenterBuckets:
		c.buckets()
	case CenterCut:
		return c.cutProduct(centerUnit{c: c})
	case CenterBundle:
		return c.cutProduct(c.bundle())
	case CenterPrefix:
		c.prefix()
	case CenterNewton:
		return c.newton(profile)
	case CenterGuided:
		return c.guided()
	case CenterQuotient:
		c.quotient()
	case CenterRegroup:
		return c.regroup()
	case CenterDirect:
		c.closeAll(c.rows, c.cols, 0, 0)
	default:
		return nil, ErrShape
	}
	return c.program()
}

func (c *centerCompiler) program() (*Centered, error) {
	if c.full {
		return nil, ErrCenterLimit
	}
	outputs := make([]wire, len(c.output))
	for i, j := range c.output {
		outputs[i] = c.rows[j].value
	}
	pr, ok := c.finish(outputs)
	if !ok {
		return nil, ErrCenterLimit
	}
	return &Centered{program: pr, m: len(c.rows), n: len(c.cols), visits: c.visits, gates: len(c.ops)}, nil
}

// A suffix point appearing on both sides shifts the argument by +1
// if the centers agree there, by -1 otherwise.
func (c *centerCompiler) shift(mask uint64) int {
	return bits.OnesCount64(mask) - 2*bits.OnesCount64(mask&(c.p^c.q))
}
func (c *centerCompiler) closeAll(rows, cols []centerLabel, h, neg int) {
	if !c.spend(uint64(len(rows)) * uint64(len(cols))) {
		return
	}
	for i, r := range rows {
		if c.full {
			return
		}
		y := r.value
		for _, s := range cols {
			a := c.delta.term(h, neg, r.offset+s.offset+c.shift(r.mask&s.mask))
			y = c.add(y, c.scale(s.value, a))
		}
		rows[i].value = y
	}
}
