package hierarchy

// A sweep groups equal ratios between two rows on the named columns.
// heavy is the union of all groups of size >= threshold. least is one
// of the smallest such groups. pair records ANY two equal positions,
// even if their group is smaller than the threshold.
type histogram struct {
	heavy, least []int
	pair         [2]int
	repeated     bool
}

func (v view) sweep(r, s, threshold int, cols []int) histogram {
	type bucket struct{ count, first int }
	counts := make(map[ratio]bucket, len(cols))
	keys := make([]ratio, len(cols))
	var out histogram
	var best ratio
	for k, j := range cols {
		key := frac(v.get(r, j), v.get(s, j))
		b := counts[key]
		if b.count == 0 {
			b.first = j
		} else if !out.repeated {
			out.pair = [2]int{b.first, j}
			out.repeated = true
		}
		b.count++
		counts[key] = b
		keys[k] = key
	}
	lo := len(cols) + 1
	for k, key := range keys {
		size := counts[key].count
		if size >= threshold {
			out.heavy = append(out.heavy, cols[k])
			if size < lo {
				lo = size
				best = key
			}
		}
	}
	if lo <= len(cols) {
		out.least = make([]int, 0, lo)
		for k, key := range keys {
			if key == best {
				out.least = append(out.least, cols[k])
			}
		}
	}
	return out
}

// When each row of a transfer has fewer than m/2 corrections, two
// rows from the same group have two common uncorrected positions
// for even m. For odd m>=5, use three rows and inclusion-exclusion.
// For m=3, four rows repeat an outer index. With denser exceptional
// rows the shortcut can miss a factorization.
func (v view) minor(rows, cols []int, m int, whole bool) (histogram, bool) {
	needed := 2
	if m == 3 {
		needed = 4
	} else if m%2 != 0 {
		needed = 3
	}
	if whole {
		needed = 2*needed - 1
	}
	for i := 1; i < min(len(rows), needed); i++ {
		for j := range i {
			h := v.sweep(rows[j], rows[i], m, cols)
			if h.repeated {
				return h, true
			}
		}
	}
	return histogram{}, false
}

func serial(n int) []int {
	a := make([]int, n)
	for i := range n {
		a[i] = i
	}
	return a
}

// In a generic member, a vanishing 2-by-2 minor belongs to one
// quadrant. At least one pair, of rows or of columns, has a heavy
// half. Select a fresh pair from its smallest heavy group: the first
// repeated pair itself need not lie in that half.
func (v view) halves(b int) (r, c [2][]int, ok bool) {
	m, n := b/2, v.n
	all := serial(n)
	x, yes := v.minor(all, all, m, true)
	if !yes {
		return
	}
	u := v.transpose()
	var y histogram
	if len(x.heavy) != 0 {
		y = u.sweep(x.least[0], x.least[1], m, all)
	} else {
		y = u.sweep(x.pair[0], x.pair[1], m, all)
		if len(y.heavy) == 0 {
			return
		}
		x = v.sweep(y.least[0], y.least[1], m, all)
	}
	if len(x.heavy) != n/2 || len(y.heavy) != n/2 {
		return
	}
	r = [2][]int{y.heavy, complement(n, y.heavy)}
	c = [2][]int{x.heavy, complement(n, x.heavy)}
	switch {
	case len(x.least) == m && len(y.least) == b:
	case len(x.least) == b && len(y.least) == m:
		c[0], c[1] = c[1], c[0]
	default:
		return
	}
	return r, c, true
}

// Each forward quadrant has b-by-m rank-one rectangles. A seed of
// exactly m columns (one inner index) reveals the outer row classes,
// or a seed of b rows reveals the inner column classes first.
func (v view) quadrant(rows, cols []int, b int) (outer, inner [][]int) {
	m := b / 2
	h, ok := v.minor(rows, cols, m, false)
	if !ok {
		return nil, nil
	}
	u := v.transpose()
	if len(h.heavy) == len(cols) && len(h.least) == m {
		outer = v.classes(rows, h.least, m, b)
		if outer != nil {
			inner = u.classes(cols, outer[0], b, m)
		}
	} else {
		t := u.sweep(h.pair[0], h.pair[1], m, rows)
		if len(t.heavy) != len(rows) || len(t.least) != b {
			return nil, nil
		}
		inner = u.classes(cols, t.least, b, m)
		if inner != nil {
			outer = v.classes(rows, inner[0], m, b)
		}
	}
	return
}

func (v view) minorIndices(b int) *branches {
	rows, cols, ok := v.halves(b)
	if !ok {
		return nil
	}
	var left, right, p, q [2][][]int
	for g := range 2 {
		left[g], q[g] = v.quadrant(rows[g], cols[g], b)
		right[g], p[1-g] = v.transpose().quadrant(cols[g], rows[1-g], b)
	}
	z := &branches{b: b}
	for g := range 2 {
		z.rows[g] = crossing(v.n, b, left[g], p[g])
		z.cols[g] = crossing(v.n, b, right[g], q[g])
		if z.rows[g] == nil || z.cols[g] == nil {
			return nil
		}
	}
	return z
}
