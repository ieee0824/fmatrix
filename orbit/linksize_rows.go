package orbit

// Track the two largest physical values, including repeated copies.
// Only the identity of a largest value matters when combining maxima.
type sizeTop struct {
	first, second, id int
}

func (t *sizeTop) add(v, id, mult int) {
	if v > t.first {
		t.first, t.second, t.id = v, t.first, id
		if mult >= 2 {
			t.second = v
		}
	} else {
		t.second = max(t.second, v)
	}
}

// The largest two distances max(low_j, start_j-k). If the two
// maxima come from distinct rows, each is a candidate for second place.
func sizeLargestTwo(low, start sizeTop, k int) (int, int) {
	a, b := low.first, start.first-k
	second := max(low.second, start.second-k)
	if low.id != start.id {
		second = max(second, min(a, b))
	}
	return max(a, b), second
}

type sizeRow struct {
	low, start, mult, initial int
	lo, hi                    sizeTop
}

type sizeTotals struct {
	// Sum over ordered pairs, and the least singleton correction.
	dist, correction int64
	radius           int64
}

// Return lower bounds in terms for the branch excluding one row and
// the branch of groups of size <= m-2. The caller has at least 3 rows.
func (s *sizeMatrix) rowBounds(plain []int) ([]int, []int) {
	m, n := len(s.active), s.n
	labels, num, _ := s.groupTypes()
	mult, rep := make([]int, num), make([]int, num)
	for _, row := range s.active {
		t := labels[row]
		mult[t]++
		rep[t] = row * n
	}
	w := newRadiusSweep(num, n)
	store := symbolCounter(n)
	total := make([]sizeTotals, n)
	local := make([]int64, n)
	minimum := make([]int, n)
	first := true
	for i, base := range rep {
		if mult[i] == 0 {
			continue // The all-zero type may have been removed.
		}
		w.reset()
		x := s.a[base : base+n]
		row := sizeRow{low: store.symbols(x, nil, s.opt.NoSigns), start: rowCount(x, nil), mult: mult[i]}
		for j, other := range rep {
			if mult[j] == 0 {
				continue
			}
			y := s.a[other : other+n]
			a, b := store.symbols(x, y, s.opt.NoSigns), rowCount(x, y)
			w.add(j, a, b, mult[j])
			row.lo.add(a, j, mult[j])
			row.hi.add(b, j, mult[j])
		}
		clear(local)
		// accumulate consumes the active bins, but preserves the lists
		// of times at which each distance stops moving.
		row.initial = w.sum
		w.accumulate(row.low, row.start, row.mult, local, minimum)
		row.addCapped(w, m, first, local, total)
		first = false
	}

	drop, small := make([]int, n), make([]int, n)
	for k, t := range total {
		// The pair sum is bounded by m*m*n. Divide before converting
		// to a machine int, and never scale this sum by radiusUnit.
		num := int64(plain[k]) + t.dist/2 + t.correction
		drop[k] = int((num + int64(m-2)) / int64(m-1))
		plus := int64(2*(plain[k]-minimum[k])) * radiusUnit / int64(m-2)
		small[k] = roundBound(t.radius+plus) / 2
	}
	return drop, small
}

// local[k] is mult times the unrestricted, rounded-down radius. If the
// average for the nearest K=m-2 rows is greater than distance K+1, the
// cap binds and the first K give the optimum. Otherwise local is valid
// unchanged. This needs no copy of the sweep's active-set history.
func (r sizeRow) addCapped(w *radiusSweep, m int, first bool, local []int64, total []sizeTotals) {
	sum, moving := r.initial, m
	capacity := m - 2
	for k, radius := range local {
		for i := w.heads[k]; i != 0; i = w.events[i-1].next {
			moving -= w.events[i-1].count
		}
		f := max(r.low, r.start-k)
		top, second := sizeLargestTwo(r.lo, r.hi, k)
		num := 2*f + sum - top - second
		if num > capacity*second {
			radius = int64(r.mult) * (int64(num) * radiusUnit / int64(capacity))
		}
		t := &total[k]
		t.radius += radius
		t.dist += int64(sum) * int64(r.mult)
		adjust := int64(capacity*f - sum)
		if first || adjust < t.correction {
			t.correction = adjust
		}
		sum -= moving
	}
}
