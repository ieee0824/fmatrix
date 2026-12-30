package rowsum

// A partial row meets some but not all members of a set C. A box is
// safe if no atom outside C occurs in a full and a partial row. The
// removed rectangle is replaced by its two sides and one dependency:
// the new atom must be bound to the new output during reconstruction.
func replaceBox(a relation, rows, cols []bool) relation {
	b := relation{rows: a.rows + 1, cols: a.cols + 1, edges: make([]edge, 0, len(a.edges))}
	for _, e := range a.edges {
		if !rows[e.row] || !cols[e.col] {
			b.edges = append(b.edges, e)
		}
	}
	for y, full := range rows {
		if full {
			b.edges = append(b.edges, edge{y, a.cols})
		}
	}
	for x, in := range cols {
		if in {
			b.edges = append(b.edges, edge{a.rows, x})
		}
	}
	return b
}

// Find one safe common neighbourhood, or return the graph unchanged.
// "complete" means every pair was inspected, not merely that we tried.
// Debit an upper bound for building the index and for each full test.
func factorOne(a relation, budget *int64) (b relation, complete bool) {
	scan := int64(len(a.edges)) + int64(a.rows) + int64(a.cols)
	if *budget < scan {
		return a, false
	}
	*budget -= scan
	rows, atoms, rev, w, ok := adjacent(a, *budget)
	if !ok {
		return a, false
	}
	*budget -= w
	m, k := len(rows.offset)-1, len(atoms.offset)-1
	seen := make([]int, k)
	type hit struct{ stamp, count int }
	shared := make([]hit, m)
	in, full := make([]bool, k), make([]bool, m)
	coverage := make([]int, m)
	safe := func(y, z int) bool {
		clear(in)
		clear(coverage)
		size := 0
		for _, x := range rows.at(z) {
			if seen[x] != y+1 {
				continue
			}
			size++
			in[x] = true
			for _, u := range atoms.at(x) {
				coverage[u]++
			}
		}
		for u, d := range coverage {
			full[u] = d == size
		}
		for x, yes := range in {
			if yes {
				continue
			}
			complete, partial := false, false
			for _, u := range atoms.at(x) {
				if full[u] {
					complete = true
				} else if coverage[u] > 0 {
					partial = true
				}
				if complete && partial {
					return false
				}
			}
		}
		return true
	}
	for y := range m {
		for _, x := range rows.at(y) {
			seen[x] = y + 1
		}
		for _, x := range rows.at(y) {
			for _, z := range atoms.at(x) {
				if y >= z {
					continue
				}
				t := &shared[z]
				if t.stamp != y+1 {
					*t = hit{stamp: y + 1}
				}
				t.count++
				if t.count != 2 {
					continue
				}
				if *budget < scan {
					return a, false
				}
				*budget -= scan
				if safe(y, z) {
					if rev {
						return replaceBox(a, in, full), false
					}
					return replaceBox(a, full, in), false
				}
			}
		}
	}
	return a, true
}

func factor(a relation, budget *int64) (relation, bool) {
	for {
		b, complete := factorOne(a, budget)
		if b.rows == a.rows {
			return b, complete
		}
		a = b
	}
}

// Resolve all virtual inputs against their partner outputs and emit a
// topological order. A marker never uses itself. Reversing successive
// substitutions proves acyclicity even when a newer marker is needed
// to compute an older one. Use an explicit stack for long chains.
func unfactor(b circuit, m, k int) circuit {
	if b.inputs == k {
		return b
	}
	c := start(m, k)
	c.lower = b.lower
	ref := make([]id, 1+b.inputs+len(b.sums))
	for i := 1; i <= k; i++ {
		ref[i] = id(i)
	}
	var stack []id
	for y, src := range b.out[:m] {
		if src == 0 {
			continue
		}
		stack = append(stack, src)
		for len(stack) > 0 {
			t := stack[len(stack)-1]
			if ref[t] != 0 {
				stack = stack[:len(stack)-1]
				continue
			}
			if int(t) <= b.inputs {
				v := b.out[m+int(t)-k-1]
				if ref[v] == 0 {
					stack = append(stack, v)
					continue
				}
				ref[t] = ref[v]
			} else {
				e := b.sums[int(t)-b.inputs-1]
				if ref[e.a] == 0 {
					stack = append(stack, e.a)
					continue
				}
				if ref[e.b] == 0 {
					stack = append(stack, e.b)
					continue
				}
				ref[t] = c.add(ref[e.a], ref[e.b])
			}
			stack = stack[:len(stack)-1]
		}
		c.out[y] = ref[src]
	}
	return c
}
