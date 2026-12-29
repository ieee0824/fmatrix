// Package hierarchy tries to recover a recursive exact factorization of
// a fixed square matrix from its entries alone. The two index orders may
// be unrelated. Recognition uses positive integers. Other inputs and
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
	transforms []transfer
	children   []Matrix
}
type transfer struct {
	v           []int64 // positive and v[unit]=1 if unit>=0
	unit        int
	corrections []correction
}
type correction struct {
	i, j int
	z    int64
}

// Stats covers the whole program. Counts refer to one input column.
// A selected unit per transfer is free. Other nonzero weights, even
// +/-1, count as multiplies. Levels counts non-leaf depths.
type Stats struct {
	Order, Levels, Internal, Leaves int
	Transfers, Corrections          int
	Multiplies, Additions           int
}

// Compile tries to infer the index groups and sparse corrections, then
// verifies every local identity over the integers before using it.
// Inputs must be n by n, in row-major order. They are not retained.
func Compile(a []int64, n int) (*Matrix, error) {
	if n <= 0 || len(a)/n != n || len(a)%n != 0 || len(a) > math.MaxInt/64 {
		return nil, ErrShape
	}
	m := build(a, n, false)
	return &m, nil
}

func (z *branches) maps(side, g int) (rows, cols []int) {
	if side == 0 {
		return z.rows[g], z.cols[g]
	}
	return z.cols[g], z.rows[1-g]
}

func build(a []int64, n int, owned bool) Matrix {
	b := int(math.Sqrt(float64(n)))
	if b >= 6 && b%2 == 0 && b*b == n {
		if z := discover(a, n, b); z != nil {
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
			for _, h := range l.transforms {
				s.Transfers++
				s.Corrections += len(h.corrections)
				s.Multiplies += len(h.v) + len(h.corrections)
				if h.unit >= 0 {
					s.Multiplies--
				}
				s.Additions += len(h.v) - 1 + len(h.corrections)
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
			bytes += space(l.children) + space(l.transforms)
			for _, h := range l.transforms {
				bytes += space(h.v) + space(h.corrections)
			}
			for i := range l.children {
				bytes += l.children[i].storage()
			}
		}
	}
	return bytes
}
