package orbit

type edge struct{ u, v, cost int }

// Dense Prim with a virtual zero vertex. Store only the current
// best edge per exterior vertex. Evaluate each unordered pair once.
func (w *compiler) prim(exact bool) []edge {
	best := make([]edge, w.n+1)
	for i := 1; i <= w.n; i++ {
		best[i] = edge{0, i, w.maxEdge() + 1}
	}
	tree := make([]edge, 0, w.n)
	u := 0
	for len(tree) < w.n {
		k := 0
		for v := 1; v <= w.n; v++ {
			if best[v].cost < 0 {
				continue
			}
			c := w.distance(u, v, exact)
			if c < best[v].cost {
				best[v] = edge{u, v, c}
			}
			if k == 0 || best[v].cost < best[k].cost {
				k = v
			}
		}
		tree = append(tree, best[k])
		best[k].cost = -1
		u = k
	}
	return tree
}

type partition []int

func (p partition) root(i int) int {
	for p[i] >= 0 {
		j := p[i]
		if p[j] >= 0 {
			p[i] = p[j]
		}
		i = j
	}
	return i
}

// Replacing the old graph by any of its minimum spanning trees
// preserves connectivity at every cost threshold. Merging passes
// never requires retaining more than two trees.
func overlay(old, next []edge, m, n int) []edge {
	start := make([]int, m+1)
	for _, set := range [][]edge{old, next} {
		for _, e := range set {
			start[e.cost]++
		}
	}
	total := 0
	for c, k := range start {
		start[c] = total
		total += k
	}
	sorted := make([]edge, total)
	for _, set := range [][]edge{old, next} {
		for _, e := range set {
			sorted[start[e.cost]] = e
			start[e.cost]++
		}
	}
	sets := make(partition, n+1)
	for j := range sets {
		sets[j] = -1
	}
	tree := old[:0]
	for _, e := range sorted {
		a, b := sets.root(e.u), sets.root(e.v)
		if a == b {
			continue
		}
		if sets[a] > sets[b] {
			a, b = b, a
		}
		sets[a] += sets[b]
		sets[b] = a
		tree = append(tree, e)
		if len(tree) == n {
			break
		}
	}
	return tree
}

type arc struct{ next, to int }

// A parent always precedes its children in the returned array.
// The input tree is undirected and may combine many frames.
func rootTree(tree []edge, n int) []edge {
	heads := make([]int, n+1)
	arcs := make([]arc, 0, 2*n)
	for _, e := range tree {
		arcs = append(arcs, arc{heads[e.u], e.v})
		heads[e.u] = len(arcs)
		arcs = append(arcs, arc{heads[e.v], e.u})
		heads[e.v] = len(arcs)
	}
	out := tree[:0]
	for pos := -1; pos < len(out); pos++ {
		u, from := 0, -1
		if pos >= 0 {
			u, from = out[pos].v, out[pos].u
		}
		for h := heads[u]; h > 0; h = arcs[h-1].next {
			if v := arcs[h-1].to; v != from {
				out = append(out, edge{u, v, 0})
			}
		}
	}
	return out
}
