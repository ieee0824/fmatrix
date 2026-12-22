package residual

import (
	"math"
	"math/bits"
)

// TryCentered looks for a common row of A and column of B directly
// in dense data. It verifies an optimal constant center at every inner
// position, the event and product limits, and exact FP32 arithmetic.
// It may miss a useful choice; on failure use another method. Neither
// input is retained. The caller must use positive dimensions and valid
// slice lengths. Zero budget fields have the same defaults as TryPaths.
func TryCentered(a, b []float32, m, k, n int, budget Budget) (*StateProduct, bool) {
	if !size(m, k) || !size(k, n) || !size(m, n) || len(a) != m*k || len(b) != k*n {
		panic(ErrShape)
	}
	if budget.MaxValues < 0 || budget.MaxProducts < 0 {
		panic(ErrOptions)
	}
	limit := budget.MaxValues
	if limit == 0 {
		if denseSample(a, m, k, false) || denseSample(b, k, n, true) {
			return nil, false
		}
		limit = (int64(len(a)) + int64(len(b))) / 8
	}
	maxK := budget.MaxProducts
	if maxK == 0 {
		maxK = max(int64(m)*int64(n)/4, int64(m)+int64(k)+int64(n))
	}
	l := &Baseline{m: m, k: k, offset: make([]uint32, m+1), split: make([]uint32, m)}
	centers := make([]float32, k)
	freq := make([]uint32, k)
	for t := range k {
		centers[t] = nominate(a[t:], k, m)
	}
	width, ok := l.fixedLeft(a, centers, freq, limit)
	if !ok {
		return nil, false
	}
	q := &StateProduct{left: l, n: n, offset: make([]uint32, k+1), split: make([]uint32, k), uniform: true}
	q.mixed = l.changes > 0 && l.offset[1] > l.split[0]
	s := newCenterScan(k, n, limit-int64(len(l.entries)))
	for t := range k {
		row := b[t*n : (t+1)*n]
		c := nominate(row, 1, n)
		start := len(s.data)
		for retry := false; ; retry = true {
			if !s.initial(0, c) {
				return nil, false
			}
			q.split[t] = uint32(len(s.data))
			if !s.row(row, nil, c) {
				return nil, false
			}
			if wins(c, n, len(s.data)-int(q.split[t])) {
				break
			}
			if retry {
				return nil, false
			}
			c = majority(row, 1, n)
			s.data = s.data[:start]
		}
		q.updates += int(q.split[t]) - start
		q.offset[t+1] = uint32(len(s.data))
		if t+1 == k/32 {
			s.reserve(0, t+1, k, true)
		}
		width := int64(freq[t])
		if centers[t] != 0 {
			width++
		}
		q.products += width * int64(len(s.data)-start)
		if q.products > maxK {
			return nil, false
		}
	}
	q.entries = s.finish()
	if !q.fixedGrid(width).Exact() && !q.ProductGrid().Exact() && !q.PeakGrid().Exact() {
		return nil, false
	}
	return q, true
}

// The first equal pair can belong to an atypical run. Correct only
// those columns that failed the frequency check, then repeat the
// contiguous scan once. A retry does not raise the event budget.
func (l *Baseline) fixedLeft(a, centers []float32, freq []uint32, limit int64) (uint32, bool) {
	m, k := l.m, l.k
	s := newCenterScan(m, k, limit)
	for retry := false; ; retry = true {
		s.data = s.data[:0]
		for t, c := range centers {
			if !s.initial(t, c) {
				return 0, false
			}
		}
		l.changes = len(s.data)
		var width uint32
		for i := range m {
			l.split[i] = uint32(len(s.data))
			if !s.row(a[i*k:(i+1)*k], centers, 0) {
				return 0, false
			}
			l.offset[i+1] = uint32(len(s.data))
			width = max(width, l.offset[i+1]-l.split[i])
			if i+1 == m/32 {
				s.reserve(l.changes, i+1, m, false)
			}
		}
		clear(freq)
		for _, e := range s.data[l.changes:] {
			freq[e.j]++
		}
		ok := true
		for t, c := range centers {
			if wins(c, m, int(freq[t])) {
				continue
			}
			if retry {
				return 0, false
			}
			centers[t] = majority(a[t:], k, m)
			ok = false
		}
		if ok {
			l.entries = s.finish()
			return width, true
		}
	}
}

// Boyer-Moore cancellation with one initial zero vote. On a tie
// try zero. Neither result is trusted until
// the exact exception counts have been checked.
func majority(x []float32, stride, h int) float32 {
	var c float32
	balance := 1
	for i := range h {
		v := x[i*stride]
		if balance == 0 {
			c = v
		}
		if v == c {
			balance++
		} else {
			balance--
		}
	}
	if balance == 0 {
		return 0
	}
	return c
}

// Each intermediate uses at most one row of point corrections and
// one persistent row. Each term meets at most one right center and
// one right point at any particular column. Used only on fixed centers.
func (q *StateProduct) fixedGrid(width uint32) Grid {
	l := q.left
	if q.products == 0 {
		return Grid{}
	}
	ex, ey := 128, 128
	c := largest(l.entries[:l.changes], &ex)
	r := largest(l.entries[l.changes:], &ex)
	b := largest(q.entries, &ey)
	factor := 1
	if q.updates > 0 && q.updates < len(q.entries) {
		factor = 2
	}
	// Scaling binary32 by powers of two is exact in binary64 for
	// this range. Before multiplication each coefficient is bounded
	// by 2^24+1. Saturation cannot change a positive proof.
	units := func(v float32, e int) uint64 {
		return uint64(min(float64(over), math.Ldexp(float64(v), -e)))
	}
	a := uint64(l.changes)*units(c, ex) + uint64(width)*units(r, ex)
	u := min(uint64(over), a) * units(b, ey) * uint64(factor)
	return Grid{ex + ey, min(u, uint64(over))}
}

// Nonzero finite terms only. The implicit bit cannot affect the
// trailing-zero count of a subnormal with nonzero mantissa.
func largest(entries []entry, exponent *int) float32 {
	low, high := *exponent, uint32(0)
	for _, e := range entries {
		u := math.Float32bits(e.x) & 0x7fffffff
		z := bits.TrailingZeros32(u | 1<<23)
		low = min(low, max(1, int(u>>23))-150+z)
		high = max(high, u)
	}
	*exponent = low
	return math.Float32frombits(high)
}

// Adjacent equal observations give a cheap candidate. With isolated
// exceptions and a strict majority, one such pair must exist on the
// cycle and every equal pair has the right value. The verification
// below remains valid for arbitrary inputs.
func nominate(x []float32, stride, h int) float32 {
	first := x[0]
	a := first
	for i := 1; i < h; i++ {
		b := x[i*stride]
		if a == b {
			return a
		}
		a = b
	}
	if a == first {
		return first
	}
	return 0
}

func wins(c float32, n, different int) bool {
	same := int64(n - different)
	if c == 0 {
		same++
	}
	return same*2 >= int64(n)+1
}

type centerScan struct {
	data  []entry
	limit int64
}

func newCenterScan(h, w int, limit int64) centerScan {
	limit = min(limit, int64(h)*int64(w))
	guess := min(limit, 2*(int64(h)+int64(w)), 1<<16)
	return centerScan{make([]entry, 0, guess), limit}
}

// Estimate the eventual size after a small prefix. On the left,
// exceptions from many columns arrive in an uneven order. Allow
// some headroom there. Limit the speculative allocation to 8 MiB.
// The estimate never affects acceptance or retained bytes.
func (s *centerScan) reserve(start, rows, total int, right bool) {
	count := int64(len(s.data)-start) * int64(total) / int64(rows)
	if !right {
		count += count / 8
	}
	capacity := min(s.limit, 1<<20, int64(start)+count)
	if capacity > int64(cap(s.data)) {
		p := make([]entry, len(s.data), capacity)
		copy(p, s.data)
		s.data = p
	}
}

func (s *centerScan) finish() []entry {
	if len(s.data) == cap(s.data) {
		return s.data
	}
	dst := make([]entry, len(s.data))
	copy(dst, s.data)
	return dst
}

func (s *centerScan) initial(i int, x float32) bool {
	if math.Float32bits(x) == 0 {
		return true
	}
	return s.change(i, x, 0)
}

func (s *centerScan) change(i int, x, c float32) bool {
	u := math.Float32bits(x)
	d := float32(x - c)
	if int64(len(s.data)) >= s.limit || u == 1<<31 || u&0x7fffffff >= 0x7f800000 || float32(x-d) != c || float32(c+d) != x {
		return false
	}
	s.data = append(s.data, entry{uint32(i), d})
	return true
}

func (s *centerScan) row(row, centers []float32, c float32) bool {
	j, ok := s.blocks(row, centers, c)
	if !ok {
		return false
	}
	for ; j < len(row); j++ {
		if centers != nil {
			c = centers[j]
		}
		x := row[j]
		if math.Float32bits(x) != math.Float32bits(c) && !s.change(j, x, c) {
			return false
		}
	}
	return true
}
