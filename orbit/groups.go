package orbit

import "slices"

// Grouping bounds the best Arithmetic price over all row partitions
// and signed column trees. Labels and Groups can be passed directly
// to CompileGroups. Labels is nil for a single group.
type Grouping struct {
	Labels []int
	Groups int
	// EdgeLower allows an independent row partition on every edge.
	// Lower also uses incompatibilities and the row type bound.
	EdgeLower, Lower, Upper int
	// Exact certifies the optimum. False leaves a gap in the bounds.
	Exact bool
}

// GroupBound chooses a row partition using only the matrix. Its upper
// price is attained by CompileGroups with Exact, Arithmetic and the
// same NoSigns option. There is no prescribed limit on the group count.
// For fixed-width words this takes O(m*n*n) time and O(m+n) extra space.
func GroupBound(a []int64, m, n int, noSigns bool) (Grouping, error) {
	if !valid(m, n) || len(a) != m*n {
		return Grouping{}, ErrShape
	}
	w := compiler{
		a: a, m: m, n: n,
		opt:  Options{Objective: Arithmetic, Search: Exact, NoSigns: noSigns},
		keys: make([]uint64, m+1), tmp: make([]int, m+1), modeIDs: make([]int, m+1),
	}
	tree := w.groupTree()
	out := Grouping{}
	// Weights 0 and 1 join zero columns to the root and signed copies
	// of a nonzero column to each other, respectively.
	d, copies := 0, 0
	for _, e := range tree {
		out.EdgeLower += e.cost
		if e.cost >= 2 {
			d++
		} else if e.cost == 1 {
			copies++
		}
	}
	out.Lower = out.EdgeLower
	labels, g, conflict := w.groupClosure(tree)
	if g == 1 {
		labels = nil
	}
	if conflict == nil {
		out.Labels, out.Groups = labels, g
		out.Upper, out.Exact = out.Lower, true
		return out, nil
	}

	// A feasible solution pays two more on a conflicting edge or
	// omits such an edge. Price the cheapest possible replacement.
	out.Lower += w.groupGap(tree, conflict)
	out.Upper = 2*m*n + 1
	try := func(labels []int, groups int) int {
		if groups == 1 {
			labels = nil
		}
		w.g, w.labels = groups, labels
		if !w.groupRows() {
			panic("orbit: invalid internal grouping")
		}
		price := 0
		for _, e := range w.prim(true) {
			price += e.cost
		}
		if price < out.Upper || price == out.Upper && groups < out.Groups {
			out.Upper, out.Groups, out.Labels = price, groups, labels
		}
		return price
	}
	types, count, hist := w.groupTypes()
	typePrice := try(types, count)
	out.Lower = max(out.Lower, groupTypeBound(typePrice, d, copies, hist))
	if out.Lower < out.Upper && count != 1 {
		// A zero row can always stand apart for free. In unsigned
		// lexicographic order it is the first type, when present.
		active, p := 0, 0
		for f, k := range hist {
			active += f * k
			p += k
		}
		var pooled []int
		groups := 1
		if active < m {
			groups = 2
			pooled = make([]int, m)
			for i, b := range types {
				if b != 0 {
					pooled[i] = 1
				}
			}
		}
		global := try(pooled, groups)
		if p <= 2 {
			// These two candidates exhaust the partitions of active types.
			out.Lower = out.Upper
		} else {
			ratio := (active + 1) / 2
			out.Lower = max(out.Lower, copies+(global-copies+ratio-1)/ratio)
		}
	}
	if out.Lower < out.Upper && g != 1 {
		try(labels, g)
	}
	if out.Lower < out.Upper && d == 2 {
		bound, pair, groups := w.groupTwo(tree, types, count, copies)
		out.Lower = max(out.Lower, bound)
		if out.Lower < out.Upper {
			try(pair, groups)
		}
	}
	if out.Lower < out.Upper {
		if anchor, groups := w.groupAnchor(tree); groups != 0 {
			try(anchor, groups)
		}
	}
	out.Exact = out.Lower == out.Upper
	return out, nil
}

type groupEdge struct {
	u, v, cost int
	sign       int64
}

// Leave row indices sorted by signed difference for the closure pass.
// Arithmetic in the key expression wraps exactly as in Plan.Mul.
func (w *compiler) groupEdgeCost(u, v int, sign int64) int {
	ids := w.modeIDs[:w.m]
	for i := range ids {
		ids[i] = i
		w.keys[i] = uint64(w.at(i*w.n, v) - sign*w.at(i*w.n, u))
	}
	w.sort(ids)
	distinct := 0
	var last uint64
	for _, i := range ids {
		if key := w.keys[i]; key != last {
			distinct++
			last = key
		}
	}
	return w.charge(u, v, distinct)
}

func (w *compiler) groupTree() []groupEdge {
	best := make([]groupEdge, w.n+1)
	tree := make([]groupEdge, 0, w.n)
	u := 0
	for len(tree) < w.n {
		k := 0
		for v := 1; v <= w.n; v++ {
			if best[v].cost < 0 {
				continue
			}
			e := groupEdge{u, v, w.groupEdgeCost(u, v, 1), 1}
			if u != 0 && !w.opt.NoSigns {
				if c := w.groupEdgeCost(u, v, -1); c < e.cost {
					e.cost, e.sign = c, -1
				}
			}
			if u == 0 || e.cost < best[v].cost {
				best[v] = e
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

// Compute closure under the required equalities. Rebuild a graph of
// old classes on each edge for linear worst-case time per edge without
// assumptions on hash tables or union-find.
func (w *compiler) groupClosure(tree []groupEdge) ([]int, int, []bool) {
	labels := make([]int, w.m)
	for i := range labels {
		labels[i] = i
	}
	g := w.m
	head := make([]int, w.m)
	arcs := make([]arc, 0, 2*w.m)
	stack := make([]int, 0, w.m)
	mark := make([]int, w.m)
	conflict := make([]bool, len(tree))
	ids := w.modeIDs[:w.m]
	add := func(x, y int) {
		arcs = append(arcs, arc{next: head[x], to: y})
		head[x] = len(arcs)
	}
	for h, e := range tree {
		if g == 1 {
			break
		}
		w.groupEdgeCost(e.u, e.v, e.sign)
		clear(head[:g])
		arcs = arcs[:0]
		for k := 1; k < len(ids); k++ {
			i, j := ids[k-1], ids[k]
			if w.keys[i] == 0 || w.keys[i] != w.keys[j] || labels[i] == labels[j] {
				continue
			}
			add(labels[i], labels[j])
			add(labels[j], labels[i])
		}
		if len(arcs) == 0 {
			continue
		}
		// Only edges that actually join classes are needed to witness
		// the closure. Their number is at most m-1.
		conflict[h] = true
		clear(mark[:g])
		next := 0
		for start := range g {
			if mark[start] != 0 {
				continue
			}
			next++
			mark[start] = next
			stack = append(stack, start)
			for len(stack) > 0 {
				x := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				for p := head[x]; p != 0; p = arcs[p-1].next {
					y := arcs[p-1].to
					if mark[y] == 0 {
						mark[y] = next
						stack = append(stack, y)
					}
				}
			}
		}
		for i, old := range labels {
			labels[i] = mark[old] - 1
		}
		g = next
	}
	// A repeated nonzero value cannot share its class with a zero
	// or with another repeated value. A nonzero singleton is free
	// to join either kind of class, paying one residual.
	for h, e := range tree {
		w.groupEdgeCost(e.u, e.v, e.sign)
		clear(mark[:g])
		for lo := 0; lo < len(ids); {
			hi := lo + 1
			key := w.keys[ids[lo]]
			for hi < len(ids) && w.keys[ids[hi]] == key {
				hi++
			}
			if key == 0 || hi-lo > 1 {
				for _, i := range ids[lo:hi] {
					j := labels[i]
					if mark[j] != 0 && mark[j] != hi {
						conflict[h] = true
						return labels, g, conflict
					}
					mark[j] = hi
				}
			}
			lo = hi
		}
	}
	return labels, g, nil
}

// The tree is in parent-first order. For each source, fill the
// maximum marked edge on every path first upwards to the root, then
// downwards to all remaining vertices. -1 means no marked edge.
func (w *compiler) groupGap(tree []groupEdge, marked []bool) int {
	parent := make([]int, w.n+1)
	weight := make([]int, w.n+1)
	sign := make([]int64, w.n+1)
	for h, e := range tree {
		parent[e.v], sign[e.v] = e.u, e.sign
		weight[e.v] = -1
		if marked[h] {
			weight[e.v] = e.cost
		}
	}
	best := 2
	path := make([]int, w.n+1)
	for u := 0; u < w.n; u++ {
		for i := range path {
			path[i] = -2
		}
		path[u] = -1
		for j := u; j != 0; j = parent[j] {
			path[parent[j]] = max(path[j], weight[j])
		}
		for _, e := range tree {
			if path[e.v] == -2 {
				path[e.v] = max(path[e.u], weight[e.v])
			}
		}
		for v := u + 1; v <= w.n; v++ {
			if path[v] < 0 {
				continue
			}
			for _, s := range [...]int64{1, -1} {
				if s < 0 && (u == 0 || w.opt.NoSigns) {
					continue
				}
				if (parent[v] == u && sign[v] == s) || (parent[u] == v && sign[u] == s) {
					continue
				}
				best = min(best, w.groupEdgeCost(u, v, s)-path[v])
				if best == 0 {
					return 0
				}
			}
		}
	}
	return best
}

// Test the classes of each single difference on the selected topology.
// Keep one partition to refit by an unrestricted MST. Testing every
// partition with its own MST here would cost another factor n.
func (w *compiler) groupAnchor(tree []groupEdge) ([]int, int) {
	a := *w
	a.rows, a.ends = make([]int, w.m), make([]int, w.m+1)
	labels, best := make([]int, w.m), make([]int, w.m)
	limit, groups := 2*w.m*w.n+w.n+1, 0
	for _, e := range tree {
		a.groupEdgeCost(e.u, e.v, e.sign)
		a.g = 0
		var last uint64
		for k, i := range a.modeIDs[:w.m] {
			if k == 0 || a.keys[i] != last {
				a.ends[a.g] = k
				a.g++
				last = a.keys[i]
			}
			labels[i], a.rows[k] = a.g-1, i*w.n
		}
		if a.g == 1 || a.g == w.m {
			continue
		}
		a.labels, a.ends[a.g] = labels, w.m
		price := 0
		for _, f := range tree {
			price += a.distance(f.u, f.v, true)
			if price >= limit {
				break
			}
		}
		if price < limit {
			limit, groups = price, a.g
			labels, best = best, labels
		}
	}
	return best, groups
}

// Group identical rows and count nonzero types by multiplicity.
func (w *compiler) groupTypes() ([]int, int, []int) {
	ids := w.modeIDs[:w.m]
	for i := range ids {
		ids[i] = i
	}
	for j := w.n - 1; j >= 0; j-- {
		for i := range ids {
			w.keys[i] = uint64(w.a[i*w.n+j])
		}
		w.sort(ids)
	}
	labels := make([]int, w.m)
	hist := make([]int, w.m+1)
	g := 0
	for lo := 0; lo < len(ids); {
		start := ids[lo] * w.n
		row := w.a[start : start+w.n]
		hi := lo + 1
		for hi < len(ids) {
			pos := ids[hi] * w.n
			if !slices.Equal(row, w.a[pos:pos+w.n]) {
				break
			}
			hi++
		}
		for _, v := range row {
			if v != 0 {
				hist[hi-lo]++
				break
			}
		}
		for _, i := range ids[lo:hi] {
			labels[i] = g
		}
		g++
		lo = hi
	}
	return labels, g, hist
}

// At group size t, b is the sum of the t-1 smallest multiplicities.
// The products are at most 2*(m*n)^2, so int64 suffices under valid().
// Keep the cost of duplicate columns outside the ratio. Each distinct
// active row also requires at least one term.
func groupTypeBound(price, d, copies int, hist []int) int {
	if d <= 1 {
		return price
	}
	lower := price
	p, b := 0, 0
	for f, count := range hist {
		for range count {
			p++
			if d-1+b < p*d-1 {
				den := int64(p*d - 1)
				num := int64(price-copies) * int64(d-1+b)
				lower = min(lower, copies+int((num+den-1)/den))
			}
			b += f
		}
	}
	return max(lower, copies+2*p)
}
