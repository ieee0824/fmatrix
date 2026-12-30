package rowsum

// prefix scans inputs in a single common order. suffix[p] is the last
// gate extending p. It belongs to the current input exactly when its ID
// exceeds the fence. This interns (prefix, atom) without a map per row.
func prefix(a relation, transpose, byFrequency bool) circuit {
	m, k := a.rows, a.cols
	if transpose {
		m, k = k, m
	}
	c := start(m, k)
	ends := make([]int, k+1)
	targets := make([]int, len(a.edges))
	for _, e := range a.edges {
		x := e.col
		if transpose {
			x = e.row
		}
		ends[x+1]++
	}
	order := make([]int, k)
	if byFrequency {
		next := make([]int, m+1)
		for _, d := range ends[1:] {
			next[d]++
		}
		start := 0
		for d := m; d >= 0; d-- {
			n := next[d]
			next[d] = start
			start += n
		}
		for x, d := range ends[1:] {
			order[next[d]] = x
			next[d]++
		}
	} else {
		for i := range order {
			order[i] = i
		}
	}
	for x := 0; x < k; x++ {
		ends[x+1] += ends[x]
	}
	for _, e := range a.edges {
		r, x := e.row, e.col
		if transpose {
			r, x = x, r
		}
		ends[x+1]--
		targets[ends[x+1]] = r
	}
	starts := append(ends[1:], len(targets))
	suffix := make([]id, 1+k+len(a.edges))
	for _, j := range order {
		x := id(j + 1)
		fence := id(k + len(c.sums))
		for _, r := range targets[starts[j]:starts[j+1]] {
			p := c.out[r]
			if p == 0 {
				c.out[r] = x
				continue
			}
			if suffix[p] <= fence {
				suffix[p] = c.add(p, x)
			}
			c.out[r] = suffix[p]
		}
	}
	return c
}

// For a nonempty residual, all row supports are distinct, with at
// least two elements each. The same holds for the transpose. Every
// such output needs its own gate. Include both inequalities.
func finish(a relation, s *Stats) circuit {
	if min(a.rows, a.cols) <= 5 {
		s.ExactCores++
		return small(a)
	}
	lower := max(a.rows, 2*a.cols-a.rows)
	best := prefix(a, false, false)
	for i := 1; i < 4 && len(best.sums) > lower; i++ {
		rev := i >= 2
		p := prefix(a, rev, i&1 != 0)
		cost := len(p.sums)
		if rev {
			cost += a.cols - a.rows
		}
		if cost < len(best.sums) {
			if rev {
				p = p.transpose()
			}
			best = p
		}
	}
	best.lower = lower
	s.CoreEdges += len(a.edges)
	s.CoreRows += a.rows
	s.CoreAtoms += a.cols
	return best
}
