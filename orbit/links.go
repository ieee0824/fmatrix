package orbit

import "slices"

// CompileLinks minimizes Arithmetic for a fixed number of nonroot
// edges. The second return value gives all n exact prices indexed by
// the number of nonroot edges, including any compulsory additions.
// Use links=-1 to select the least price, preferring fewer links on
// ties. g and labels follow CompileGroups. The column graph is implicit.
func CompileLinks(a []int64, m, n int, labels []int, g, links int, noSigns bool) (*Plan, []int, error) {
	if links < -1 || links >= n {
		return nil, nil, ErrShape
	}
	w, err := prepare(a, m, n, labels, g, Options{Objective: Arithmetic, Search: Exact, NoSigns: noSigns})
	if err != nil {
		return nil, nil, err
	}
	p := linkCurve(n, func(u, v int) int { return w.distance(u, v, true) })
	if links < 0 {
		links = slices.Index(p.price, slices.Min(p.price))
	}
	result := w.emit(p.tree(links))
	if result.stat.Price != p.price[links] || result.stat.RootEdges != n-links {
		panic("orbit: inconsistent link profile")
	}
	return result, p.price, nil
}

type saving struct {
	edge
	gain int
}

type linksProfile struct {
	roots, price []int
	ranked       []saving
}

// Build an MST on the real columns. For every cutoff the resulting
// forest has exactly the same components as all edges up to that cost.
// The arrays below are linear in the number of columns.
func linkCurve(n int, cost func(int, int) int) linksProfile {
	p := linksProfile{roots: make([]int, n+1), price: make([]int, n)}
	for v := 1; v <= n; v++ {
		p.roots[v] = cost(0, v)
		p.price[0] += p.roots[v]
	}
	best := make([]edge, n+1)
	chosen := make([]bool, n+1)
	tree := make([]edge, 0, n-1)
	u := 1
	for len(tree) < n-1 {
		chosen[u] = true
		k := 0
		for v := 1; v <= n; v++ {
			if chosen[v] {
				continue
			}
			c := cost(u, v)
			if best[v].u == 0 || c < best[v].cost {
				best[v] = edge{u, v, c}
			}
			if k == 0 || best[v].cost < best[k].cost {
				k = v
			}
		}
		tree = append(tree, best[k])
		u = k
	}
	slices.SortStableFunc(tree, func(a, b edge) int { return a.cost - b.cost })
	p.ranked = make([]saving, 0, n-1)
	sets := linkSets(n)
	low := slices.Clone(p.roots)
	for _, e := range tree {
		x, y := sets.root(e.u), sets.root(e.v)
		p.ranked = append(p.ranked, saving{e, max(low[x], low[y]) - e.cost})
		low[sets.join(x, y)] = min(low[x], low[y])
	}
	slices.SortStableFunc(p.ranked, func(a, b saving) int { return b.gain - a.gain })
	for j, s := range p.ranked {
		p.price[j+1] = p.price[j] - s.gain
	}
	return p
}

func linkSets(n int) partition {
	p := make(partition, n+1)
	for j := range p {
		p[j] = -1
	}
	return p
}

// Both arguments must be distinct roots.
func (p partition) join(a, b int) int {
	if p[a] > p[b] {
		a, b = b, a
	}
	p[a] += p[b]
	p[b] = a
	return a
}

// Any prefix by decreasing saving is feasible. Recompute the
// cheapest root of each retained component, as a discarded merge
// may have contained the previous cheapest representative.
func (p linksProfile) tree(k int) []edge {
	n := len(p.price)
	sets := linkSets(n)
	tree := make([]edge, 0, n)
	for _, s := range p.ranked[:k] {
		sets.join(sets.root(s.u), sets.root(s.v))
		tree = append(tree, s.edge)
	}
	rep := make([]int, n+1)
	for v := 1; v <= n; v++ {
		a := sets.root(v)
		if rep[a] == 0 || p.roots[v] < p.roots[rep[a]] {
			rep[a] = v
		}
	}
	for _, v := range rep {
		if v != 0 {
			tree = append(tree, edge{0, v, p.roots[v]})
		}
	}
	return tree
}
