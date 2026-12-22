package corner

import (
	"slices"
	"sort"
	"unsafe"
)

type span struct {
	lo, hi      int // source range in the original row
	begin, end  int // queries strictly within this row's span
	sum, moment int64
}

// SpanPlan sums all queries on either side of a source interval in
// bulk. It uses a single global orientation. Even a long source can
// have no interior queries if all other changes lie outside its span.
type SpanPlan struct {
	m, k, n    int
	byColumn   bool
	src, query []Entry
	jobs       []span
	initial    []int64
	counts     Counts
}

// PrepareSpans selects the orientation with fewer interior queries.
// Ties favour contiguous output rows. Like Prepare, this stores no
// product of values from opposite inputs.
func PrepareSpans(a, b *Matrix) (*SpanPlan, error) { return spans(a, b, byDegree) }

// PrepareRowSpans uses the same interval formula with contiguous
// output rows regardless of the number of interior queries.
func PrepareRowSpans(a, b *Matrix) (*SpanPlan, error) { return spans(a, b, byRow) }

// PrepareColSpans applies the interval formula to transposed operands.
func PrepareColSpans(a, b *Matrix) (*SpanPlan, error) { return spans(a, b, byCol) }

func spans(a, b *Matrix, how mode) (*SpanPlan, error) {
	if err := compatible(a, b); err != nil {
		return nil, err
	}
	p := &SpanPlan{m: a.m, k: a.n, n: b.n, counts: Counts{Left: len(a.data), Right: len(b.data)}}
	if len(a.data) == 0 || len(b.data) == 0 {
		return p, nil
	}
	if how != byCol {
		p.src, p.query = a.data, b.data
		p.jobs, p.counts.Rows = spanJobs(p.src, p.query, p.k)
	}
	if how == byCol || (how == byDegree && p.counts.Rows > 0) {
		src, query := transpose(b.data, p.n), transpose(a.data, p.k)
		jobs, v := spanJobs(src, query, p.k)
		if how == byCol || v < p.counts.Rows {
			p.src, p.query, p.jobs = src, query, jobs
			p.byColumn = true
			p.counts.Rows, p.counts.Cols = 0, v
		}
	}
	p.counts.Visits = p.counts.Rows + p.counts.Cols
	p.counts.Sources = uint64(len(p.src))
	width := p.n
	if p.byColumn {
		width = p.m
	}
	p.initial = make([]int64, width)
	for _, f := range p.query {
		p.initial[f.Col] += int64(p.k-int(f.Row)) * f.Value
	}
	// A forward scan can now maintain the two outside sums for all
	// owners. The order is independent of the output row order.
	slices.SortFunc(p.jobs, func(x, y span) int {
		if d := p.src[x.hi-1].Col - p.src[y.hi-1].Col; d != 0 {
			return int(d)
		}
		return x.lo - y.lo
	})
	return p, nil
}

func spanJobs(src, dst []Entry, k int) ([]span, uint64) {
	var jobs []span
	var count uint64
	for lo := 0; lo < len(src); {
		hi := lo
		var sum, h int64
		for hi < len(src) && src[hi].Row == src[lo].Row {
			x := src[hi]
			sum += x.Value
			h += x.Value * int64(k-int(x.Col))
			hi++
		}
		first, last := src[lo].Col, src[hi-1].Col
		end := sort.Search(len(dst), func(i int) bool { return dst[i].Row >= last })
		begin := end
		if first < last {
			begin = sort.Search(end, func(i int) bool { return dst[i].Row > first })
		}
		count = addCount(count, end-begin)
		jobs = append(jobs, span{lo, hi, begin, end, sum, h})
		lo = hi
	}
	return jobs, count
}

// Dims reports the logical matrix dimensions.
func (p *SpanPlan) Dims() (m, k, n int) { return p.m, p.k, p.n }

// ByColumn reports the chosen orientation even when both counts are zero.
func (p *SpanPlan) ByColumn() bool { return p.byColumn }

// Counts reports the interior queries. There is also a linear
// sweep of the target list and an outer sum for each output.
func (p *SpanPlan) Counts() Counts { return p.counts }

// Bytes counts the retained backing arrays, excluding output and work.
func (p *SpanPlan) Bytes() int64 {
	size := int64(cap(p.src))*16 + int64(cap(p.jobs))*int64(unsafe.Sizeof(span{})) + int64(cap(p.initial))*8
	if len(p.query) > 0 && &p.query[0] != &p.src[0] {
		size += int64(cap(p.query)) * 16
	}
	return size
}

// WorkLen returns the number of int64 words required by Mul.
func (p *SpanPlan) WorkLen() int { return 2 * len(p.initial) }

// Mul overwrites the row-major output. dst and work must not overlap.
func (p *SpanPlan) Mul(dst, work []int64) error {
	if p == nil || !fits(len(dst), p.m, p.n) || len(work) < p.WorkLen() {
		return ErrShape
	}
	if len(p.jobs) == 0 {
		clear(dst)
		return nil
	}
	height, width, step, stride := p.m, p.n, p.n, 1
	if p.byColumn {
		height, width, step, stride = p.n, p.m, 1, p.n
	}
	if len(p.jobs) != height {
		clear(dst)
	}
	early, late := work[:width], work[width:width*2]
	clear(early)
	copy(late, p.initial)
	cursor := 0
	for _, j := range p.jobs {
		for _, v := range p.query[cursor:j.end] {
			early[v.Col] += v.Value
			late[v.Col] -= v.Value * int64(p.k-int(v.Row))
		}
		cursor = j.end
		src := p.src[j.lo:j.hi]
		row := dst[int(src[0].Row)*step:]
		if stride == 1 {
			z := row[:width]
			for u, x := range early {
				z[u] = j.moment*x + j.sum*late[u]
			}
		} else {
			for u, x := range early {
				row[u*stride] = j.moment*x + j.sum*late[u]
			}
		}
		var sum, h int64
		for _, f := range p.query[j.begin:j.end] {
			for src[0].Col < f.Row {
				sum += src[0].Value
				h += int64(src[0].Col) * src[0].Value
				src = src[1:]
			}
			row[int(f.Col)*stride] += (h - int64(f.Row)*sum) * f.Value
		}
	}
	restore(dst, p.n)
	return nil
}
