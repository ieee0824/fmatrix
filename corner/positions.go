package corner

import (
	"slices"
	"unsafe"
)

// PositionPlan accumulates the left response at the distinct inner
// positions of F. No previous output row is needed.
type PositionPlan struct {
	m, k, n int
	left    []Entry
	rows    []positionRow
	times   []int32
	terms   []positionTerm
	ends    []int // nil if each column has at most one term
	units   []unitResponse
	ranks   []int32 // one-based, zero denotes no mark
}

type unitResponse struct{ length, split int32 }

func singleUnitRows(data []Entry) bool {
	for i := range data {
		if data[i].Value != 1 || i > 0 && data[i].Row == data[i-1].Row {
			return false
		}
	}
	return true
}

type positionRow struct {
	lo, hi, split int
	moment        int64
}

type positionTerm struct {
	index int
	value int64
}

// PreparePositions groups terms of F by output column, replacing each
// inner coordinate with its rank among the d coordinates used by F.
// The product requires d words, independently of k and of output size.
func PreparePositions(a, b *Matrix) (*PositionPlan, error) {
	return preparePositions(a, b, nil)
}

func preparePositions(a, b *Matrix, cache *PositionLeft) (*PositionPlan, error) {
	if err := compatible(a, b); err != nil {
		return nil, err
	}
	p := &PositionPlan{m: a.m, k: a.n, n: b.n}
	if len(a.data) == 0 || len(b.data) == 0 {
		return p, nil
	}
	size := 0
	ends := make([]int, p.n)
	for i, f := range b.data {
		if i == 0 || f.Row != b.data[i-1].Row {
			size++
		}
		ends[f.Col]++
	}
	p.times = make([]int32, 0, size)
	one := slices.Max(ends) == 1
	if one && unitEntries(b.data) && singleUnitRows(a.data) {
		p.ranks = make([]int32, p.n)
		for _, f := range b.data {
			if len(p.times) == 0 || f.Row != p.times[len(p.times)-1] {
				p.times = append(p.times, f.Row)
			}
			p.ranks[f.Col] = int32(len(p.times))
		}
		p.units = make([]unitResponse, p.m)
		for _, e := range a.data {
			at, _ := slices.BinarySearch(p.times, e.Col)
			p.units[e.Row] = unitResponse{int32(p.k) - e.Col, int32(at)}
		}
		return p, nil
	}
	if one {
		p.terms = make([]positionTerm, p.n)
	} else {
		p.terms = make([]positionTerm, len(b.data))
		count := 0
		for j, d := range ends {
			ends[j], count = count, count+d
		}
		p.ends = ends
	}
	for _, f := range b.data {
		if len(p.times) == 0 || f.Row != p.times[len(p.times)-1] {
			p.times = append(p.times, f.Row)
		}
		at := int(f.Col)
		if !one {
			at = ends[f.Col]
			ends[f.Col]++
		}
		p.terms[at] = positionTerm{len(p.times) - 1, f.Value}
	}
	p.left = a.data
	if cache == nil {
		p.rows, _ = positionRows(a, p.times)
		return p, nil
	}
	p.rows = cache.rows
	if !cache.single {
		return p, nil
	}
	p.rows = slices.Clone(p.rows)
	for i := range p.rows {
		r := &p.rows[i]
		if r.hi == r.lo+1 {
			r.split, _ = slices.BinarySearch(p.times, p.left[r.lo].Col)
		}
	}
	return p, nil
}

func positionRows(a *Matrix, times []int32) ([]positionRow, bool) {
	var single bool
	rows := make([]positionRow, 0, min(a.m, len(a.data)))
	for lo := 0; lo < len(a.data); {
		hi := lo
		var h int64
		for hi < len(a.data) && a.data[hi].Row == a.data[lo].Row {
			x := a.data[hi]
			h += x.Value * int64(a.n-int(x.Col))
			hi++
		}
		split := 0
		if hi == lo+1 {
			single = true
			if times != nil {
				split, _ = slices.BinarySearch(times, a.data[lo].Col)
			}
		}
		rows = append(rows, positionRow{lo, hi, split, h})
		lo = hi
	}
	return rows, single
}

// Dims reports the logical dimensions of A and B.
func (p *PositionPlan) Dims() (m, k, n int) { return p.m, p.k, p.n }

// WorkLen returns the number of int64 words required by Mul.
func (p *PositionPlan) WorkLen() int { return len(p.times) }

// Bytes counts retained backing arrays once on the current target.
func (p *PositionPlan) Bytes() int64 {
	return 16*int64(cap(p.left)) + int64(cap(p.rows))*int64(unsafe.Sizeof(positionRow{})) +
		4*int64(cap(p.times)) + int64(cap(p.terms))*int64(unsafe.Sizeof(positionTerm{})) +
		int64(cap(p.ends))*int64(unsafe.Sizeof(int(0))) +
		8*int64(cap(p.units)) + 4*int64(cap(p.ranks))
}

func (p *PositionPlan) unitRow(x unitResponse, row, w []int64) {
	if x.length > 0 {
		for i := range w[:x.split] {
			w[i] += int64(x.length)
		}
		for i, v := range p.times[x.split:] {
			w[int(x.split)+i] += int64(int32(p.k) - v)
		}
	}
	var acc int64
	for j, id := range p.ranks {
		if id != 0 {
			acc += w[id-1]
		}
		row[j] = acc
	}
}

func (p *PositionPlan) update(w []int64, r positionRow) {
	src := p.left[r.lo:r.hi]
	if len(src) == 1 {
		for i := range w[:r.split] {
			w[i] += r.moment
		}
		v := src[0].Value
		for i, x := range p.times[r.split:] {
			w[r.split+i] += v * int64(p.k-int(x))
		}
		return
	}
	h := r.moment
	var slope int64
	for i, t := range p.times {
		for len(src) > 0 && src[0].Col < t {
			e := src[0]
			slope += e.Value
			h -= e.Value * int64(p.k-int(e.Col))
			src = src[1:]
		}
		w[i] += h + slope*int64(p.k-int(t))
	}
}

func (p *PositionPlan) emit(row, w []int64) {
	var acc int64
	if len(w) == 0 {
		clear(row)
		return
	}
	if p.ends == nil {
		for j, t := range p.terms {
			acc += w[t.index] * t.value
			row[j] = acc
		}
		return
	}
	lo := 0
	for j, hi := range p.ends {
		for _, t := range p.terms[lo:hi] {
			acc += w[t.index] * t.value
		}
		row[j] = acc
		lo = hi
	}
}

// Mul overwrites dst using a nonoverlapping work slice. No allocation
// or read from the result is required, including between successive rows.
func (p *PositionPlan) Mul(dst, work []int64) error {
	if p == nil || !fits(len(dst), p.m, p.n) || len(work) < p.WorkLen() {
		return ErrShape
	}
	return p.run(dst, work[:p.WorkLen()], nil)
}

// Visit uses WorkLen()+n words and supplies each row in order. The
// callback may read but must not modify or retain its argument.
func (p *PositionPlan) Visit(work []int64, fn func(int, []int64) error) error {
	if p == nil || p.m <= 0 || fn == nil || len(work)-p.n < p.WorkLen() {
		return ErrShape
	}
	return p.run(work[:p.n:p.n], work[p.n:][:p.WorkLen()], fn)
}

func (p *PositionPlan) run(dst, w []int64, fn func(int, []int64) error) error {
	clear(w)
	rows := p.rows
	for i := range p.m {
		row := dst[:p.n:p.n]
		if p.units != nil {
			p.unitRow(p.units[i], row, w)
		} else {
			if len(rows) > 0 && int(p.left[rows[0].lo].Row) == i {
				p.update(w, rows[0])
				rows = rows[1:]
			}
			p.emit(row, w)
		}
		if fn == nil {
			dst = dst[p.n:]
		} else if err := fn(i, row); err != nil {
			return err
		}
	}
	return nil
}
