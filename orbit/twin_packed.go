package orbit

import "unsafe"

// TwinPacked stores the same two signed forests and mixed difference
// matrix as a TwinPlan. The immutable byte streams are decoded in
// execution order, without reconstructing the steps or sparse matrix.
type TwinPacked struct {
	m, n, bound                         int
	buf                                 []byte
	row, col                            twinAxisSize
	count                               int32
	rowMode, colMode, positions, values uint8
}

type TwinPackedStats struct {
	Terms, RowLinks, ColLinks                                   int
	RowBytes, ColBytes, PositionBytes, ValueBytes, PayloadBytes uint64
}

// Pack does not search for different trees. It owns its result, may
// reorder independent operations, and needs no extra work in Mul.
// See docs/ORBIT_TWIN_PACKED.md for the representation and limits.
func (p *TwinPlan) Pack() *TwinPacked {
	if p == nil || p.m <= 0 || p.n <= 0 {
		return nil
	}
	q := &TwinPacked{m: p.m, n: p.n, bound: p.bound, count: int32(len(p.terms))}
	var rows, cols, values []byte
	q.row, q.rowMode, rows = twinPackAxis(p.m, p.row, false)
	q.col, q.colMode, cols = twinPackAxis(p.n, p.col, true)
	terms, positions := q.encodePositions(p.terms, rows, cols)
	q.values, values = twinPackValues(terms)
	q.buf = make([]byte, len(rows)+len(cols)+len(positions)+len(values))
	at := 0
	for _, data := range [][]byte{rows, cols, positions, values} {
		at += copy(q.buf[at:], data)
	}
	return q
}

func (p *TwinPacked) Rows() int     { return p.m }
func (p *TwinPacked) Cols() int     { return p.n }
func (p *TwinPacked) RowLinks() int { return int(p.row.edges) }
func (p *TwinPacked) ColLinks() int { return int(p.col.edges) }
func (p *TwinPacked) Lower() int    { return p.bound }

// Operations uses the original TwinPlan convention, charging one
// multiply-add per term even for unit coefficients.
func (p *TwinPacked) Operations() (products, adds int) {
	return int(p.count), int(p.count) + p.RowLinks() + p.ColLinks()
}

func (p *TwinPacked) Stats() TwinPackedStats {
	r := p.row.bytes(p.m, p.rowMode)
	c := p.col.bytes(p.n, p.colMode)
	idx := p.positionBytes()
	return TwinPackedStats{
		Terms: int(p.count), RowLinks: p.RowLinks(), ColLinks: p.ColLinks(),
		RowBytes: uint64(r), ColBytes: uint64(c), PositionBytes: uint64(idx),
		ValueBytes: uint64(len(p.buf) - r - c - idx), PayloadBytes: uint64(len(p.buf)),
	}
}

func (p *TwinPacked) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) + uint64(cap(p.buf))
}

func (p *TwinPacked) WorkLen(width int) int {
	if p == nil || p.m <= 0 || p.n <= 0 || width <= 0 || width > maxElements/max(p.m, p.n) {
		return 0
	}
	return p.n * width
}

// Mul computes y=A*x modulo 2^64. The input and output may overlap.
// The work array must be disjoint from both.
func (p *TwinPacked) Mul(y, x []int64, width int, work []int64) error {
	need := p.WorkLen(width)
	if need == 0 || len(x) != need || len(y) != p.m*width {
		return ErrShape
	}
	if len(work) < need {
		return ErrWork
	}
	r := p.row.bytes(p.m, p.rowMode)
	c := r + p.col.bytes(p.n, p.colMode)
	rows, cols := p.buf[:r], p.buf[r:c]
	v := work[:need]
	copy(v, x)
	clear(y)
	p.col.apply(cols, p.n, p.colMode, v, width, true)
	p.applyTerms(y, v, width, rows, cols, p.buf[c:])
	p.row.apply(rows, p.m, p.rowMode, y, width, false)
	return nil
}
