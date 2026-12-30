package orbit

import (
	"errors"
	"unsafe"
)

// ErrSubbasis means that the specified order does not admit the required
// unit pivot or exact relation in Z/(2^64). Compilation never rounds,
// divides by a nonunit, or silently weakens the incidence bound.
var ErrSubbasis = errors.New("orbit: subbasis needs an exact relation and an odd oldest pivot")

// BasisStats separates the tree on transformed rows from the triangular
// operation which restores the original outputs. MaxRow and MaxColumn
// count the diagonal of the row transform as well.
type BasisStats struct {
	Tree                                Stats
	Rank, References, MaxRow, MaxColumn int
	RecoveryProducts                    int
}

// BasisPlan evaluates A*x as L^(-1)*((L*A)*x). It owns its data and can be
// shared across callers with separate output and work buffers.
type BasisPlan struct {
	tree *Plan
	// target is a topological order of physical rows. Sources in each
	// relation are earlier targets, but their physical IDs may be larger.
	target, end, source []int32
	coeff               []int64
	stat                BasisStats
}

func (p *BasisPlan) Rows() int         { return p.tree.Rows() }
func (p *BasisPlan) Cols() int         { return p.tree.Cols() }
func (p *BasisPlan) Stats() BasisStats { return p.stat }

// WorkLen is the number of int64 cells required by Mul, or zero for an
// unsupported width. Row recovery reuses the output itself.
func (p *BasisPlan) WorkLen(width int) int {
	if p == nil || p.tree == nil {
		return 0
	}
	return p.tree.WorkLen(width)
}

func (p *BasisPlan) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) + p.tree.RetainedBytes() +
		4*(uint64(cap(p.target))+uint64(cap(p.end))+uint64(cap(p.source))) +
		8*uint64(cap(p.coeff))
}

// Operations counts scalar operations per RHS. The inner tree follows
// Plan.Operations. For recovery, coefficients +/-1 use an explicit
// addition or subtraction, without a scalar product.
func (p *BasisPlan) Operations() (products, adds int) {
	products, adds = p.tree.Operations()
	return products + p.stat.RecoveryProducts, adds + p.stat.References
}

// Mul has the alias and shape contract of Plan.Mul. All arithmetic is
// exact modulo 2^64. Inputs and outputs may overlap. Work must be separate.
func (p *BasisPlan) Mul(y, x []int64, width int, work []int64) error {
	if p == nil || p.tree == nil {
		return ErrShape
	}
	if err := p.tree.Mul(y, x, width, work); err != nil {
		return err
	}
	pos := 0
	for k, id := range p.target {
		dst := y[int(id)*width:][:width]
		for ; pos < int(p.end[k]); pos++ {
			src := y[int(p.source[pos])*width:][:width]
			switch c := p.coeff[pos]; c {
			case 1:
				for j, v := range src {
					dst[j] += v
				}
			case -1:
				for j, v := range src {
					dst[j] -= v
				}
			default:
				for j, v := range src {
					dst[j] += c * v
				}
			}
		}
	}
	return nil
}

// CompileSubbasis accepts row-major A (m by n) and B (m by r).
// r may be zero and redundant columns are allowed. The row order of B
// is the construction order. Over this ring some orders are unsupported.
// The inner tree uses signs according to opt and no additional offsets.
func CompileSubbasis(a []int64, m, n int, b []int64, r int, opt Options) (*BasisPlan, error) {
	return compileSubbasis(a, m, n, nil, m, b, r, opt, false)
}

// CompileGroupSubbasis accepts a g by r basis B in label order. It uses
// the first physical row in each group as representative. The remaining
// rows use successive differences in the physical order within that group.
// For g=1 pass nil labels. For g>=2 every label 0,...,g-1 must occur.
func CompileGroupSubbasis(a []int64, m, n int, labels []int, g int, b []int64, r int, opt Options) (*BasisPlan, error) {
	return compileSubbasis(a, m, n, labels, g, b, r, opt, true)
}

func compileSubbasis(a []int64, m, n int, labels []int, g int, b []int64, r int, opt Options, grouped bool) (*BasisPlan, error) {
	if !valid(m, n) || len(a) != m*n || g < 1 || g > m || r < 0 || r > g ||
		r > 0 && g > maxElements/r || len(b) != g*r ||
		grouped && (g == 1 && len(labels) != 0 || g >= 2 && len(labels) != m) ||
		opt.Objective > Arithmetic || opt.Search > SparseExact || opt.Passes < 0 ||
		opt.Passes > maxElements || opt.Search >= Exact && opt.Passes > 1 {
		return nil, ErrShape
	}
	leaders := make([]int, g)
	group := func(i int) int {
		if g == 1 {
			return 0
		}
		return labels[i]
	}
	if grouped {
		for j := range leaders {
			leaders[j] = -1
		}
		for i := range m {
			h := group(i)
			if h < 0 || h >= g {
				return nil, ErrShape
			}
			if leaders[h] < 0 {
				leaders[h] = i
			}
		}
		for _, v := range leaders {
			if v < 0 {
				return nil, ErrShape
			}
		}
	} else {
		for i := range leaders {
			leaders[i] = i
		}
	}
	p := &BasisPlan{target: make([]int32, 0, m), end: make([]int32, 0, m)}
	if err := p.subbasisRows(leaders, b, r); err != nil {
		return nil, err
	}
	if grouped {
		// Leaders have already been restored when these instructions run.
		for i := range m {
			h := group(i)
			if i == leaders[h] {
				continue
			}
			p.subbasisTerm(leaders[h], 1)
			p.subbasisEnd(i)
			leaders[h] = i
		}
	}
	p.subbasisCounts()
	// Read all sources from the original matrix. No transformed row
	// is ever used instead of a source while building L*A.
	la := append([]int64(nil), a...)
	pos := 0
	for k, id := range p.target {
		dst := la[int(id)*n:][:n]
		for ; pos < int(p.end[k]); pos++ {
			src := a[int(p.source[pos])*n:][:n]
			c := p.coeff[pos]
			for j, v := range src {
				dst[j] -= c * v
			}
		}
	}
	tree, err := CompileGroups(la, m, n, nil, 0, opt)
	if err != nil {
		return nil, err
	}
	p.tree = tree
	p.stat.Tree = tree.Stats()
	return p, nil
}

func (p *BasisPlan) subbasisTerm(src int, c int64) {
	p.source = append(p.source, int32(src))
	p.coeff = append(p.coeff, c)
	if c != 1 && c != -1 {
		p.stat.RecoveryProducts++
	}
}

func (p *BasisPlan) subbasisEnd(id int) {
	p.target = append(p.target, int32(id))
	p.end = append(p.end, int32(len(p.coeff)))
}

func (p *BasisPlan) subbasisCounts() {
	s := &p.stat
	s.References = len(p.source)
	s.MaxRow, s.MaxColumn = 1, 1
	prev := 0
	for _, end := range p.end {
		s.MaxRow = max(s.MaxRow, 1+int(end)-prev)
		prev = int(end)
	}
	freq := make([]int, len(p.target))
	for _, src := range p.source {
		freq[src]++
		s.MaxColumn = max(s.MaxColumn, 1+freq[src])
	}
}
