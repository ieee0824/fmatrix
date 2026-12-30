package mixedrank

// Alternate between selected pairs and whole blocks. Each selected
// vertex has at most nc outgoing edges; each block can be entered by
// a choice of q and left by an independent choice of p. The complete
// set of all p×q candidate pairs is never materialized.
type arc struct{ to, local int }
type exchangeStep struct {
	next          []Pair
	mask          []bool
	bound, layers int
}

// Dependence in one side's bundle determines all available
// exchanges. A source and a sink use vertices h and blocks+h+1.
func (g grid) graph(witness []Pair) ([][]arc, bool) {
	h := len(witness)
	source, sink := h, h+g.nr*g.nc+1
	graph := make([][]arc, sink+1)
	l, r, ok := g.check(witness, true)
	if !ok {
		return nil, false
	}
	edge := func(i, j, k int) { graph[i] = append(graph[i], arc{j, k}) }
	for e := range g.nr * g.nc {
		block := e + h + 1
		for q := range g.Width {
			if l.test(e, q) >= 0 {
				edge(source, block, q)
				break
			}
			for j, x := range l.bases[l.key(e, q)] {
				if l.c[j] != 0 {
					edge(x.id, block, q)
				}
			}
		}

		for p := range g.Height {
			if r.test(e, p) >= 0 {
				edge(block, sink, p)
				break
			}
			for j, x := range r.bases[r.key(e, p)] {
				if r.c[j] != 0 {
					edge(block, x.id, p)
				}
			}
		}
	}
	return graph, true
}

func (g grid) exchange(witness []Pair, depth int) (exchangeStep, bool) {
	adj, ok := g.graph(witness)
	if !ok {
		return exchangeStep{}, false
	}
	h := len(witness)
	source, sink := h, len(adj)-1
	// A simple path has at most h+1 block visits. Depth zero is exact.
	if depth == 0 || depth > h+1 {
		depth = h + 1
	}
	parent := make([]arc, len(adj))
	level := make([]int, len(adj))
	for i := range level {
		level[i] = -1
	}
	level[source] = 0
	queue := []int{source}
	counts := make([]int, depth+1)
	for at := 0; at < len(queue); at++ {
		u := queue[at]
		if level[u] >= 2*depth {
			break
		}
		for _, e := range adj[u] {
			v := e.to
			if level[v] >= 0 {
				continue
			}
			level[v] = level[u] + 1
			parent[v] = arc{u, e.local}
			if v == sink {
				return exchangeStep{next: flip(witness, parent), layers: level[v] / 2}, true
			}
			if v < h {
				counts[level[v]/2]++
			}
			queue = append(queue, v)
		}
	}
	// At layer i, assign the reached blocks to the right, the rest
	// to the left. Only newly reached pairs are charged on both sides.
	best := 1
	for i := 2; i <= depth; i++ {
		if counts[i] < counts[best] {
			best = i
		}
	}
	mask := make([]bool, g.nr*g.nc)
	for i := range mask {
		z := level[h+1+i]
		mask[i] = z < 0 || z >= 2*best
	}
	return exchangeStep{mask: mask, bound: h + counts[best], layers: best}, true
}

// Replace the selected pairs on a shortest path with one new pair
// per block. A repeated old pair would be a two-edge loop, which
// breadth-first search cannot traverse.
func flip(old []Pair, parent []arc) []Pair {
	h := len(old)
	next := make([]Pair, 0, h+1)
	removed := make([]bool, h)
	for at := len(parent) - 1; at != h; {
		a := parent[at]
		b := parent[a.to]
		next = append(next, Pair{a.to - h - 1, a.local, b.local})
		at = b.to
		if at != h {
			removed[at] = true
		}
	}
	for i, x := range old {
		if !removed[i] {
			next = append(next, x)
		}
	}
	return next
}
