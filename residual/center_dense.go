package residual

import "math"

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
	s := newCenterScan(m, k, limit)
	for t := range k {
		c := nominate(a[t:], k, m)
		if !s.initial(t, c) {
			return nil, false
		}
		centers[t] = c
	}
	l.changes = len(s.data)
	for i := range m {
		l.split[i] = uint32(len(s.data))
		if !s.row(a[i*k:(i+1)*k], centers, 0) {
			return nil, false
		}
		l.offset[i+1] = uint32(len(s.data))
	}
	// Count the actual exceptions after the scan. The initial zero
	// votes once in the fixed-center problem.
	freq := make([]uint32, k)
	for _, e := range s.data[l.changes:] {
		freq[e.j]++
	}
	for t, c := range centers {
		if !wins(c, m, int(freq[t])) {
			return nil, false
		}
	}
	l.entries = s.finish()
	q := &StateProduct{left: l, n: n, offset: make([]uint32, k+1), split: make([]uint32, k), uniform: true}
	q.mixed = l.changes > 0 && l.offset[1] > l.split[0]
	s = newCenterScan(k, n, limit-int64(len(l.entries)))
	for t := range k {
		row := b[t*n : (t+1)*n]
		c := nominate(row, 1, n)
		start := len(s.data)
		if !s.initial(0, c) {
			return nil, false
		}
		q.updates += len(s.data) - start
		q.split[t] = uint32(len(s.data))
		if !s.row(row, nil, c) || !wins(c, n, len(s.data)-int(q.split[t])) {
			return nil, false
		}
		q.offset[t+1] = uint32(len(s.data))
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
	if !q.ProductGrid().Exact() && !q.PeakGrid().Exact() {
		return nil, false
	}
	return q, true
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
	guess := min(limit, int64(h)*int64(w), 4*(int64(h)+int64(w)), 1<<16)
	return centerScan{make([]entry, 0, guess), limit}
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
	if int64(len(s.data)) >= s.limit || u == 1<<31 || u&0x7fffffff >= 0x7f800000 || !exact(x, c) {
		return false
	}
	s.data = append(s.data, entry{uint32(i), x - c})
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
