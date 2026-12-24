package corner

import "unsafe"

// PositionLeft retains the rows and initial moments of A for repeated
// products by position sharing. It is immutable after construction.
type PositionLeft struct {
	a      *Matrix
	rows   []positionRow
	single bool
}

// PreparePositionLeft builds all left rows before any B is known.
func PreparePositionLeft(a *Matrix) (*PositionLeft, error) {
	if a == nil || !valid(a.m, a.n) {
		return nil, ErrShape
	}
	rows, single := positionRows(a, nil)
	return &PositionLeft{a, rows, single}, nil
}

// Bytes includes the retained Matrix data.
func (l *PositionLeft) Bytes() int64 {
	return l.a.Bytes() + int64(cap(l.rows))*int64(unsafe.Sizeof(positionRow{}))
}

// With prepares the right terms and the split points for singleton
// rows. Plans can share the left data with other outstanding products.
func (l *PositionLeft) With(b *Matrix) (*PositionPlan, error) {
	if l == nil {
		return nil, ErrShape
	}
	return preparePositions(l.a, b, l)
}

// OverlapLeft retains only the intervals and shape of the left operand.
type OverlapLeft struct {
	shape Matrix
	left  []level
}

// PrepareOverlapLeft prepares A for repeated direct interval joins.
func PrepareOverlapLeft(a *Matrix) (*OverlapLeft, error) {
	if a == nil || !valid(a.m, a.n) {
		return nil, ErrShape
	}
	l := &OverlapLeft{shape: Matrix{m: a.m, n: a.n, bound: a.bound}}
	if len(a.data) > 0 {
		l.left, _ = levels(timeOrder(a.data, a.n), a.m, a.n)
	}
	return l, nil
}

// Bytes counts the retained interval array.
func (l *OverlapLeft) Bytes() int64 {
	return int64(cap(l.left)) * int64(unsafe.Sizeof(level{}))
}

// With prepares B without recompiling the left intervals.
func (l *OverlapLeft) With(b *Matrix) (*OverlapPlan, error) {
	if l == nil {
		return nil, ErrShape
	}
	if err := compatible(&l.shape, b); err != nil {
		return nil, err
	}
	p := &OverlapPlan{m: l.shape.m, k: l.shape.n, n: b.n}
	if len(l.left) > 0 && len(b.data) > 0 {
		p.left = l.left
		p.right, _ = levels(b.data, p.n, p.k)
	}
	return p, nil
}
