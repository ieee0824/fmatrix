package flowcases

import (
	"errors"
	"math"
	"unsafe"
)

var (
	ErrMethod = errors.New("flowcases: unknown control")
	ErrShape  = errors.New("flowcases: invalid shape or overlapping buffers")
	ErrWork   = errors.New("flowcases: insufficient work space")
)

// Plan owns its compressed representation. Mul may run concurrently with
// separate output and scratch buffers. Neither the original matrix nor a
// right-hand side is retained.
type Plan struct {
	m, k, peak int
	cols       []column
	groups     []dictionary
}

// Compile prepares a fixed row-major int64 matrix. Row and tuple IDs
// fit in uint32. All arithmetic, including column sums, wraps mod 2^64.
//
//   - csc groups identical nonzero coefficients within each column.
//   - cscdiff also stores the sums of consecutive groups of four columns.
//   - ddc4zero skips row IDs if all evaluated four-term tuples vanish.
func Compile(name string, a []int64, m, k int) (*Plan, error) {
	if m < 1 || k < 1 || uint64(m) > math.MaxUint32 || len(a)%k != 0 || len(a)/k != m {
		return nil, ErrShape
	}
	p := &Plan{m: m, k: k}
	switch name {
	case "csc", "cscdiff":
		p.packColumns(a, name == "cscdiff")
	case "ddc4zero":
		p.packGroups(a)
	default:
		return nil, ErrMethod
	}
	return p, nil
}

// WorkLen returns the required number of int64 words, or -1 for invalid n.
func (p *Plan) WorkLen(n int) int {
	if p == nil || p.m <= 0 || n < 1 || n > math.MaxInt/max(p.m, p.k, p.peak) {
		return -1
	}
	return n * p.peak
}

func overlap(a, b []int64) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	x, y := uintptr(unsafe.Pointer(&a[0])), uintptr(unsafe.Pointer(&b[0]))
	return x < y+uintptr(len(b))*8 && y < x+uintptr(len(a))*8
}

// Mul overwrites row-major y (m by n) with A*x, x being k by n. The
// inputs, output and used part of work must be disjoint. All extraction,
// zero checks, resets and reconstruction take place inside the call.
func (p *Plan) Mul(y, x []int64, n int, work []int64) error {
	need := p.WorkLen(n)
	if need < 0 || len(y) != p.m*n || len(x) != p.k*n {
		return ErrShape
	}
	if len(work) < need {
		return ErrWork
	}
	work = work[:need]
	if overlap(y, x) || overlap(x, work) || overlap(y, work) {
		return ErrShape
	}
	switch {
	case len(p.cols) == p.k:
		p.csc(y, x, n)
	case len(p.cols) > p.k:
		p.difference(y, x, n)
	default:
		p.dictionary(y, x, n, work)
	}
	return nil
}

func storage[T any](v []T) uint64 {
	var value T
	return uint64(cap(v)) * uint64(unsafe.Sizeof(value))
}

// RetainedBytes counts the plan, all its slice capacities and descriptors,
// excluding caller-owned work, setup temporaries and allocator rounding.
func (p *Plan) RetainedBytes() uint64 {
	if p == nil {
		return 0
	}
	total := uint64(unsafe.Sizeof(*p)) + storage(p.cols) + storage(p.groups)
	for _, c := range p.cols {
		total += storage(c.rows) + storage(c.runs)
	}
	for _, g := range p.groups {
		total += storage(g.words) + storage(g.rows)
		total += storage(g.id8) + storage(g.id16) + storage(g.id32)
	}
	return total
}
