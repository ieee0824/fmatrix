package orbit

// RowGroups assigns a label to each physical row. For a single
// group Labels is nil, as in CompileGroups.
type RowGroups struct {
	Groups int
	Labels []int
}

// Discover finds repeated row groups without seeing column parents.
// Rows qualify as a pair when their difference has at most half as
// many distinct nonzero coefficients as either individual row,
// identifying opposite coefficients unless noSigns. Each row joins
// the qualifying representative with the smallest difference count.
// If a new representative would exceed limit, return a single group
// with complete=false. Even a completed partition is a heuristic.
func Discover(a []int64, m, n int, noSigns bool, limit int) (groups RowGroups, complete bool, err error) {
	if !valid(m, n) || len(a) != m*n || limit < 1 {
		return RowGroups{}, false, ErrShape
	}
	limit = min(limit, m)
	w := symbolCounter(n)
	reps := make([]int, 0, limit)
	counts := make([]int, 0, limit)
	labels := make([]int, m)
	for i := range m {
		row := a[i*n : (i+1)*n]
		q := w.symbols(row, nil, noSigns)
		at, best := -1, n+1
		for t, j := range reps {
			d := w.symbols(row, a[j*n:(j+1)*n], noSigns)
			if 2*d <= min(q, counts[t]) && d < best {
				at, best = t, d
			}
		}
		if at < 0 {
			at = len(reps)
			if at == limit {
				return RowGroups{Groups: 1}, false, nil
			}
			reps = append(reps, i)
			counts = append(counts, q)
		}
		labels[i] = at
	}
	if len(reps) == 1 {
		labels = nil
	}
	return RowGroups{Groups: len(reps), Labels: labels}, true, nil
}

func symbolCounter(n int) *compiler {
	return &compiler{keys: make([]uint64, n), modeIDs: make([]int, n), tmp: make([]int, n)}
}

// symbols is the least possible number of nonzero differences of
// a single row on a rooted (optionally signed) column tree. The
// parent choices attaining it need not work for any other row.
func (w *compiler) symbols(x, y []int64, noSigns bool) int {
	ids := w.modeIDs[:0]
	for j, v := range x {
		if y != nil {
			v -= y[j]
		}
		if v == 0 {
			continue
		}
		if !noSigns && v < 0 {
			v = -v
		}
		w.keys[j] = uint64(v)
		ids = append(ids, j)
	}
	w.sort(ids)
	n := 0
	var last uint64 // zero is excluded
	for _, i := range ids {
		if w.keys[i] != last {
			n++
			last = w.keys[i]
		}
	}
	return n
}
