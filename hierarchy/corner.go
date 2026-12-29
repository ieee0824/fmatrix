package hierarchy

// seed first tries a few entire lines. If they show no repetition,
// use a small corner that does not require an upper bound on the
// number of corrections per ROW. A repeated ratio is necessary for
// every compatible layout, even outside general position.
func (v view) seed(rows, cols []int, m int, whole bool) (histogram, bool) {
	if h, ok := v.minor(rows, cols, m, whole); ok {
		return h, true
	}
	b := 2 * m
	t, u := m+1, b+1
	if whole {
		t, u = m+b+1, 2*b+1
	}
	// In the whole matrix at least b+1 columns are in one half.
	// On that half the rows belong to at most m outer and b inner
	// groups. A repeated group forces a vanishing minor. In an
	// oriented quadrant only the m outer groups remain.
	keys := make(map[ratio]struct{}, u)
	for i := 1; i < t; i++ {
		for j := range i {
			clear(keys)
			for _, col := range cols[:u] {
				k := frac(v.get(rows[j], col), v.get(rows[i], col))
				if _, ok := keys[k]; ok {
					return v.sweep(rows[j], rows[i], m, cols), true
				}
				keys[k] = struct{}{}
			}
		}
	}
	return histogram{}, false
}
