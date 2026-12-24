package corner

import (
	"errors"
	"math"
	"unsafe"
)

// ErrMultiple means that a row of E or a column of F has more than
// one change. The general plans do not impose this restriction.
var ErrMultiple = errors.New("corner: multiple changes in one row or column")

type point struct {
	length          int32
	value, weighted int64
}

// PointPlan evaluates one signed step per row and column in output
// order. A zero length represents an empty row or column.
type PointPlan struct {
	m, k, n             int
	left, right         []point
	leftUnit, rightUnit []int32
}

func unitEntries(data []Entry) bool {
	for i := range data {
		if data[i].Value != 1 {
			return false
		}
	}
	return true
}

// PreparePoints accepts at most one mark in each row of the left
// difference matrix and each column of the right difference matrix.
// Each weighted value uses its own length, never the other input.
func PreparePoints(a, b *Matrix) (*PointPlan, error) {
	if err := compatible(a, b); err != nil {
		return nil, err
	}
	if len(a.data) > a.m || len(b.data) > b.n {
		return nil, ErrMultiple
	}
	p := &PointPlan{m: a.m, k: a.n, n: b.n}
	if unitEntries(a.data) && unitEntries(b.data) {
		p.leftUnit, p.rightUnit = make([]int32, p.m), make([]int32, p.n)
		for _, x := range a.data {
			if p.leftUnit[x.Row] != 0 {
				return nil, ErrMultiple
			}
			p.leftUnit[x.Row] = int32(p.k) - x.Col
		}
		for _, y := range b.data {
			if p.rightUnit[y.Col] != 0 {
				return nil, ErrMultiple
			}
			p.rightUnit[y.Col] = int32(p.k) - y.Row
		}
		return p, nil
	}
	p.left, p.right = make([]point, p.m), make([]point, p.n)
	for _, v := range a.data {
		if p.left[v.Row].length != 0 {
			return nil, ErrMultiple
		}
		l := int32(p.k) - v.Col
		p.left[v.Row] = point{l, v.Value, int64(l) * v.Value}
	}
	for _, v := range b.data {
		if p.right[v.Col].length != 0 {
			return nil, ErrMultiple
		}
		l := int32(p.k) - v.Row
		p.right[v.Col] = point{l, v.Value, int64(l) * v.Value}
	}
	return p, nil
}

// Dims reports the logical dimensions of A and B.
func (p *PointPlan) Dims() (m, k, n int) { return p.m, p.k, p.n }

// Bytes counts the retained backing arrays, excluding output and work.
func (p *PointPlan) Bytes() int64 {
	return (int64(cap(p.left))+int64(cap(p.right)))*int64(unsafe.Sizeof(point{})) +
		4*(int64(cap(p.leftUnit))+int64(cap(p.rightUnit)))
}

// Mul overwrites dst in one pass. The previous output row supplies
// the vertical prefix. Reading dst on entry is unnecessary.
func (p *PointPlan) Mul(dst []int64) error {
	if p == nil || !fits(len(dst), p.m, p.n) {
		return ErrShape
	}
	var prev []int64
	for i := range p.m {
		row := dst[:p.n:p.n]
		p.emit(i, row, prev)
		prev, dst = row, dst[p.n:]
	}
	return nil
}

func (p *PointPlan) emit(i int, dst, prev []int64) {
	if p.leftUnit != nil {
		x := p.leftUnit[i]
		var acc int64
		if prev == nil {
			for j, y := range p.rightUnit {
				acc += int64(min(x, y))
				dst[j] = acc
			}
		} else {
			for j, y := range p.rightUnit {
				acc += int64(min(x, y))
				dst[j] = prev[j] + acc
			}
		}
	} else if prev == nil {
		p.first(dst, p.left[i])
	} else {
		p.row(dst, prev, p.left[i])
	}
}

// Take addresses here. Copying two five-word marks per column can
// dominate the single multiply on 32-bit Go targets.
func (x *point) product(y *point) int64 {
	if x.length <= y.length {
		return x.weighted * y.value
	}
	return x.value * y.weighted
}

func (p *PointPlan) first(dst []int64, x point) {
	var s int64
	for j := range p.right {
		s += x.product(&p.right[j])
		dst[j] = s
	}
}

func (p *PointPlan) row(dst, prev []int64, x point) {
	var s int64
	for j := range p.right {
		s += x.product(&p.right[j])
		dst[j] = prev[j] + s
	}
}

// Visit delivers one row at a time using n int64 words, reusing the
// previous output in place. fn must not modify or retain the row.
func (p *PointPlan) Visit(work []int64, fn func(int, []int64) error) error {
	if p == nil || p.m <= 0 || fn == nil || len(work) < p.n {
		return ErrShape
	}
	row := work[:p.n:p.n]
	var prev []int64
	for i := range p.m {
		p.emit(i, row, prev)
		if err := fn(i, row); err != nil {
			return err
		}
		prev = row
	}
	return nil
}

// PrepareUnitSteps takes step positions directly. For 0 <= t < k,
// A[i,t] counts u[0:i+1] <= t and B[t,j] counts v[0:j+1] <= t.
// Each position must lie in [0,k]. A position at k adds no step.
// Inputs may be discarded on return. Neither dense arrays nor
// intermediate Entry slices are constructed.
func PrepareUnitSteps(u, v []int32, k int) (*PointPlan, error) {
	m, n := len(u), len(v)
	if !valid(m, k) || !valid(k, n) {
		return nil, ErrShape
	}
	x, a, err := unitLengths(u, int32(k))
	if err != nil {
		return nil, err
	}
	y, b, err := unitLengths(v, int32(k))
	if err != nil {
		return nil, err
	}
	if a > 0 && b > math.MaxInt64/a/int64(k) {
		return nil, ErrRange
	}
	return &PointPlan{m: m, k: k, n: n, leftUnit: x, rightUnit: y}, nil
}

func unitLengths(src []int32, k int32) ([]int32, int64, error) {
	lengths := make([]int32, len(src))
	var count int64
	for i, v := range src {
		if v < 0 || v > k {
			return nil, 0, ErrEntry
		}
		lengths[i] = k - v
		if v < k {
			count++
		}
	}
	return lengths, count, nil
}
