// Package hierarchy tries to recover a recursive exact factorization of
// a fixed square matrix from its entries alone. The two index orders may
// be unrelated. It looks for proportional magnitudes, then checks
// signs and all products over the integers. Other inputs and
// unsuccessful subproblems execute a direct leaf. Products are modulo
// 2^64 and agree with integer results that fit in int64.
package hierarchy

import (
	"errors"
	"math"
	"slices"
	"unsafe"
)

var (
	ErrShape = errors.New("hierarchy: invalid shape or index range")
	ErrWork  = errors.New("hierarchy: short workspace")
)

// Matrix owns all of its coefficients. A leaf stores a dense matrix
// by row. An internal node owns two sets of small block products and
// the maps from their local inputs and outputs to this node's indices.
type Matrix struct {
	n, work int
	dense   []int64
	split   *branches
}
type branches struct {
	b          int
	rows, cols [2][]int
	lines      [2][2]line
}
type line struct {
	full       []int64 // optional, in place of sparse transforms
	transforms []transfer
	children   []Matrix
}
type transfer struct {
	reuse       *reuse
	v           []int64 // nonzero, with v[unit]=1 if unit>=0
	unit        int
	corrections []correction
}
type correction struct {
	i, j int
	z    int64
}

// Stats covers the whole program. Counts refer to one input column.
// A selected unit per transfer is free. Other nonzero weights, even
// +/-1, count as multiplies. Levels counts non-leaf depths. Expanded
// transfers use all m² multipliers and store no sparse corrections.
type Stats struct {
	Order, Levels, Internal, Leaves  int
	Transfers, Corrections           int
	SharedTransfers, SavedMultiplies int
	Multiplies, Additions            int
}

// Search selects the way to recover the axes at each eligible node.
type Search uint8

const (
	// Auto first tries a small number of 2-by-2 minors. If recovering
	// or checking that candidate fails, it retries with row votes.
	Auto Search = iota
	// Votes compares four reference lines with all their peers.
	Votes
	// Minors skips the full vote. Outside the stronger assumptions on
	// the repeated ratios it may miss a split and retain a dense leaf.
	Minors
	// Refine searches two candidate halves using a reproducible order
	// of peers. It does not need singleton ratios in a child.
	Refine
)

// Options limit the search, never the accuracy of the product.
type Options struct {
	Search Search
	// MaxDepth limits the number of splits along a path. Zero means
	// unlimited. One keeps every child of the root as a dense leaf.
	MaxDepth int
	// Seed sets only the peer order for Refine. Acceptance always
	// requires exact verification of every entry.
	Seed uint64
}

var ErrOptions = errors.New("hierarchy: invalid compile options")

// Compile tries to infer the index groups and sparse corrections, then
// verifies every local identity over the integers before using it.
// Inputs must be n by n, in row-major order. They are not retained.
func Compile(a []int64, n int) (*Matrix, error) {
	return CompileWith(a, n, Options{})
}

// CompileWith compiles the same product with explicit search options.
func CompileWith(a []int64, n int, o Options) (*Matrix, error) {
	if o.Search > Refine || o.MaxDepth < 0 {
		return nil, ErrOptions
	}
	if n <= 0 || len(a)/n != n || len(a)%n != 0 || len(a) > math.MaxInt/64 {
		return nil, ErrShape
	}
	m := o.build(a, n, false, 0)
	return &m, nil
}

func (z *branches) maps(side, g int) (rows, cols []int) {
	if side == 0 {
		return z.rows[g], z.cols[g]
	}
	return z.cols[g], z.rows[1-g]
}

func (o Options) build(a []int64, n int, owned bool, depth int) Matrix {
	b := int(math.Sqrt(float64(n)))
	if b >= 6 && b%2 == 0 && b*b == n && (o.MaxDepth == 0 || depth < o.MaxDepth) {
		if z := o.discover(a, n, b, depth); z != nil {
			peak := 0
			for side := range 2 {
				for g := range 2 {
					for _, child := range z.lines[side][g].children {
						peak = max(peak, child.work)
					}
				}
			}
			return Matrix{n: n, work: n/2 + b + peak, split: z}
		}
	}
	if !owned {
		a = slices.Clone(a)
	}
	return Matrix{n: n, dense: a}
}

// WorkLen counts int64 entries, independent of the right width.
func (p *Matrix) WorkLen() int {
	if p == nil {
		return 0
	}
	return p.work
}

func (p *Matrix) Stats() Stats {
	var s Stats
	if p != nil {
		s.Order = p.n
		p.count(&s, 0)
	}
	return s
}
func (p *Matrix) count(s *Stats, depth int) {
	s.Levels = max(s.Levels, depth)
	z := p.split
	if z == nil {
		s.Leaves++
		s.Multiplies += p.n * p.n
		s.Additions += p.n * (p.n - 1)
		return
	}
	s.Internal++
	s.Additions += p.n
	for side := range 2 {
		for g := range 2 {
			l := &z.lines[side][g]
			if l.full != nil {
				s.Transfers += z.b
				s.Multiplies += len(l.full)
				s.Additions += len(l.full) - z.b*(z.b/2)
			}
			for _, h := range l.transforms {
				s.Transfers++
				s.Corrections += len(h.corrections)
				s.Multiplies += len(h.v) + len(h.corrections)
				if h.unit >= 0 {
					s.Multiplies--
				}
				s.Additions += len(h.v) - 1 + len(h.corrections)
				if h.reuse != nil {
					s.SharedTransfers++
					s.SavedMultiplies += h.reuse.saved
					s.Multiplies -= h.reuse.saved
				}
			}
			for i := range l.children {
				l.children[i].count(s, depth+1)
			}
		}
	}
}

// RetainedBytes includes slice capacities and descriptors, excluding
// allocator overhead, caller workspace and temporary recognition state.
func (p *Matrix) RetainedBytes() uint64 {
	if p == nil {
		return 0
	}
	return uint64(unsafe.Sizeof(*p)) + p.storage()
}
func space[T any](v []T) uint64 {
	var x T
	return uint64(cap(v)) * uint64(unsafe.Sizeof(x))
}
func (p *Matrix) storage() uint64 {
	z := p.split
	if z == nil {
		return space(p.dense)
	}
	bytes := uint64(unsafe.Sizeof(*z))
	for g := range 2 {
		bytes += space(z.rows[g]) + space(z.cols[g])
		for side := range 2 {
			l := &z.lines[side][g]
			bytes += space(l.children) + space(l.transforms) + space(l.full)
			for _, h := range l.transforms {
				bytes += space(h.v) + space(h.corrections) + h.reuse.storage()
			}
			for i := range l.children {
				bytes += l.children[i].storage()
			}
		}
	}
	return bytes
}
