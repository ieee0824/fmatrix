package corner

import (
	"errors"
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
	m, k, n     int
	left, right []point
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
	return int64(cap(p.left)+cap(p.right)) * int64(unsafe.Sizeof(point{}))
}

// Mul overwrites dst in one pass. The previous output row supplies
// the vertical prefix. Reading dst on entry is unnecessary.
func (p *PointPlan) Mul(dst []int64) error {
	if p == nil || !fits(len(dst), p.m, p.n) {
		return ErrShape
	}
	var prev []int64
	for _, x := range p.left {
		row := dst[:p.n:p.n]
		if prev == nil {
			p.first(row, x)
		} else {
			p.row(row, prev, x)
		}
		prev, dst = row, dst[p.n:]
	}
	return nil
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
	for i, x := range p.left {
		if i == 0 {
			p.first(row, x)
		} else {
			p.row(row, row, x)
		}
		if err := fn(i, row); err != nil {
			return err
		}
	}
	return nil
}
