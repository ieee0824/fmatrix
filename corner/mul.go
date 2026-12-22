package corner

import "errors"

// ErrStream reports that a column sweep would require an output
// buffer. Use PrepareRows for a plan that always supports Visit.
var ErrStream = errors.New("corner: streaming requires a row sweep")

// Mul writes the entire row-major product, overwriting dst. No scratch
// or allocations are needed. Intermediates use the low 64 bits of
// integer operations. The bound checked by Prepare ensures that every
// final signed result is exact, even if an intermediate wrapped.
func (p *Plan) Mul(dst []int64) error {
	if p == nil || !fits(len(dst), p.m, p.n) {
		return ErrShape
	}
	clear(dst)
	for _, j := range p.cols.jobs {
		col := int(p.cols.src[j.lo].Row)
		p.cols.add(j, dst[col:], p.n, p.k)
	}
	p.integrate(dst, nil)
	return nil
}

// CanVisit reports whether this plan can also deliver a row at a time.
func (p *Plan) CanVisit() bool { return p != nil && p.m > 0 && len(p.cols.jobs) == 0 }

// Visit delivers rows in order using 2*n signed 64-bit words of work.
// The callback may read but must not modify or retain the supplied row.
// Its first non-nil error stops iteration and is returned unchanged.
func (p *Plan) Visit(work []int64, fn func(i int, row []int64) error) error {
	if p == nil || p.m <= 0 || fn == nil || p.n > len(work)/2 {
		return ErrShape
	}
	if !p.CanVisit() {
		return ErrStream
	}
	return p.integrate(work[:2*p.n], fn)
}

func (p *Plan) integrate(dst []int64, fn func(int, []int64) error) error {
	n := p.n
	var prev []int64
	jobs := p.rows.jobs
	for i := 0; i < p.m; i++ {
		at := i
		if fn != nil {
			at = i & 1
		}
		row := dst[at*n:][:n:n]
		if fn != nil {
			clear(row)
		}
		if len(jobs) > 0 && int(p.rows.src[jobs[0].lo].Row) == i {
			p.rows.add(jobs[0], row, 1, p.k)
			jobs = jobs[1:]
		}
		var v int64
		if prev == nil {
			for q, x := range row {
				v += x
				row[q] = v
			}
		} else {
			for q, x := range row {
				v += x
				row[q] = v + prev[q]
			}
		}
		if fn != nil {
			if err := fn(i, row); err != nil {
				return err
			}
		}
		prev = row
	}
	return nil
}

// For a source at inner coordinates u and queries at v, evaluate
//
//	h(v) = sum_u x(u) * (k - max(u,v)).
//
// At each v, maintain a prefix slope and a weighted suffix. Both
// lists are sorted, so a single merge handles many output positions.
func (s *sweep) add(j job, dst []int64, stride, k int) {
	src, query := s.src[j.lo:j.hi], s.lists[j.band]
	if len(src) == 1 && j.limit == 0 {
		e := src[0]
		for len(query) > 0 && query[0].Row <= e.Col {
			f := query[0]
			dst[int(f.Col)*stride] += j.sum * f.Value
			query = query[1:]
		}
		for _, f := range query {
			dst[int(f.Col)*stride] += e.Value * int64(k-int(f.Row)) * f.Value
		}
		return
	}
	h := j.sum
	var slope int64
	for _, f := range query {
		if j.limit != 0 && s.degrees[f.Col] > j.limit {
			continue
		}
		for len(src) > 0 && src[0].Col < f.Row {
			e := src[0]
			slope += e.Value
			h -= e.Value * int64(k-int(e.Col))
			src = src[1:]
		}
		dst[int(f.Col)*stride] += (h + slope*int64(k-int(f.Row))) * f.Value
	}
}
