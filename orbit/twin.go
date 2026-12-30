package orbit

import "unsafe"

// TwinPlan applies one signed difference tree on each axis. The
// sparse coefficients are the entries of Drow A Dcol^T. The caller
// need not know either tree. See docs/ORBIT_TWIN.md.
type TwinPlan struct {
	m, n     int
	row, col []twinStep
	terms    []twinTerm
	bound    int
}

// A signed, one-based source and a zero-based destination.
// Steps are stored in execution order.
type twinStep struct{ dst, src int32 }
type twinTerm struct {
	row, col int32
	value    int64
}

func (p *TwinPlan) Rows() int     { return p.m }
func (p *TwinPlan) Cols() int     { return p.n }
func (p *TwinPlan) RowLinks() int { return len(p.row) }
func (p *TwinPlan) ColLinks() int { return len(p.col) }

// Lower returns a lower bound for every pair of signed difference
// trees on this input, charging even the first multiply-add in a row.
func (p *TwinPlan) Lower() int { return p.bound }

func (p *TwinPlan) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) +
		uint64(unsafe.Sizeof(twinStep{}))*uint64(cap(p.row)+cap(p.col)) +
		uint64(unsafe.Sizeof(twinTerm{}))*uint64(cap(p.terms))
}

// Operations counts scalar multiplications and additions (including
// subtractions) for one vector. Coefficients of +/-1 are charged.
func (p *TwinPlan) Operations() (products, adds int) {
	return len(p.terms), len(p.terms) + len(p.row) + len(p.col)
}

func (p *TwinPlan) WorkLen(width int) int {
	if p == nil || p.m <= 0 || p.n <= 0 || width <= 0 || width > maxElements/max(p.m, p.n) {
		return 0
	}
	return p.n * width
}

// Mul computes y=A*x with wrapping int64 arithmetic. Inputs and
// outputs can overlap. Work must be disjoint from both.
func (p *TwinPlan) Mul(y, x []int64, width int, work []int64) error {
	need := p.WorkLen(width)
	if need == 0 || len(x) != need || len(y) != p.m*width {
		return ErrShape
	}
	if len(work) < need {
		return ErrWork
	}
	v := work[:need]
	copy(v, x)
	clear(y)
	if width == 1 {
		twinVector(v, p.col)
		for _, t := range p.terms {
			y[t.row] += t.value * v[t.col]
		}
		twinVector(y, p.row)
		return nil
	}
	twinPanel(v, width, p.col)
	for _, t := range p.terms {
		dst := y[int(t.row)*width:][:width]
		for j, x := range v[int(t.col)*width:][:width] {
			dst[j] += t.value * x
		}
	}
	twinPanel(y, width, p.row)
	return nil
}

func twinVector(v []int64, steps []twinStep) {
	for _, e := range steps {
		if e.src > 0 {
			v[e.dst] += v[e.src-1]
		} else {
			v[e.dst] -= v[-e.src-1]
		}
	}
}

func twinPanel(v []int64, width int, steps []twinStep) {
	for _, e := range steps {
		dst := v[int(e.dst)*width:][:width]
		if e.src > 0 {
			src := v[(int(e.src)-1)*width:][:width]
			for i, x := range src {
				dst[i] += x
			}
		} else {
			src := v[(-int(e.src)-1)*width:][:width]
			for i, x := range src {
				dst[i] -= x
			}
		}
	}
}
