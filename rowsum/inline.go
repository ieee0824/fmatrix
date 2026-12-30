package rowsum

// An internal, flattened sum with exactly two operands and two uses
// can be inlined for one extra addition. Adjacent choices interfere.
// Every such vertex has at most two parents and two children.
type links struct {
	adj [4]int
	n   int
}

func (g *links) add(v int) {
	g.adj[g.n] = v
	g.n++
}

func binaryLinks(c circuit) ([]links, []int) {
	first := 1 + c.inputs
	uses := make([]int, first+len(c.sums))
	for _, e := range c.sums {
		uses[e.a]++
		uses[e.b]++
	}
	for _, x := range c.out {
		uses[x]++
	}
	var graph []links
	key := make([]int, len(uses))
	leaf := func(x id) bool { return int(x) < first || uses[x] > 1 }
	for j, e := range c.sums {
		x := first + j
		if uses[x] != 2 || !leaf(e.a) || !leaf(e.b) {
			continue
		}
		v := len(graph)
		graph = append(graph, links{})
		for _, y := range []id{e.a, e.b} {
			if u := key[y] - 1; u >= 0 {
				graph[u].add(v)
				graph[v].add(u)
			}
		}
		key[x] = v + 1
	}
	return graph, key
}

// Solve vertex cover on the bipartite double cover. A matching in
// progress still supplies an upper bound on the independence number.
// No recursive DFS is needed, even on a long alternating path.
func doubleCover(g []links, left *int64) (labels []int, upper int, done bool) {
	n := len(g)
	pair, back := make([]int, n), make([]int, n)
	fringe, from := make([]bool, n), make([]int, n)
	queue := make([]int, 0, n)
	matched := 0
	for i, u := range g {
		for _, v := range u.adj[:u.n] {
			if back[v] == 0 {
				pair[i] = v + 1
				back[v] = i + 1
				matched++
				break
			}
		}
	}
	for {
		upper = n - (matched+1)/2
		if !charge(left, int64(n)) {
			return nil, upper, false
		}
		clear(from)
		queue = queue[:0]
		for i, p := range pair {
			fringe[i] = p == 0
			if fringe[i] {
				queue = append(queue, i)
			}
		}
		end := -1
		for j := 0; j < len(queue) && end < 0; j++ {
			u := queue[j]
			for _, v := range g[u].adj[:g[u].n] {
				if from[v] != 0 {
					continue
				}
				from[v] = u + 1
				w := back[v] - 1
				if w < 0 {
					end = v
					break
				}
				if !fringe[w] {
					fringe[w] = true
					queue = append(queue, w)
				}
			}
		}
		if end < 0 {
			// Left copies outside alternating reach and right copies
			// inside it form a minimum cover. Average both copies.
			labels = make([]int, n)
			for i := range n {
				if !fringe[i] {
					labels[i]++
				}
				if from[i] != 0 {
					labels[i]++
				}
			}
			return labels, upper, true
		}
		for end >= 0 {
			u := from[end] - 1
			back[end] = u + 1
			end, pair[u] = pair[u]-1, end+1
		}
		matched++
	}
}

// A minimum integral cover can agree with all integral labels: if
// setting 1s and clearing 0s increased its size, perturb the changed
// coordinates of the fractional solution in the opposite direction.
// This preserves feasibility and strictly decreases fractional cost.
// Thus only components of half-labelled vertices need more search.
func independentLinks(g []links, left *int64) (take []bool, size, upper int, lp bool) {
	labels, upper, lp := doubleCover(g, left)
	take = make([]bool, len(g))
	if !lp {
		for i, u := range g {
			take[i] = true
			for _, v := range u.adj[:u.n] {
				if take[v] {
					take[i] = false
					break
				}
			}
			if take[i] {
				size++
			}
		}
		return take, size, upper, false
	}
	upper = 0
	// Topological order gives each vertex at most two earlier
	// neighbours. Three colours always suffice.
	colour := make([]int, len(g))
	for i, u := range g {
		if labels[i] == 0 {
			take[i] = true
			size++
			upper++
			continue
		}
		if labels[i] != 1 {
			continue
		}
		var used [3]bool
		for _, v := range u.adj[:u.n] {
			if v < i && labels[v] == 1 {
				used[colour[v]] = true
			}
		}
		for used[colour[i]] {
			colour[i]++
		}
	}
	index := make([]int, len(g))
	var vertices []int
	for i := range g {
		if labels[i] != 1 || index[i] != 0 {
			continue
		}
		vertices = append(vertices[:0], i)
		index[i] = 1
		bip := true

		var classes [3]int
		for j := 0; j < len(vertices); j++ {
			v := vertices[j]

			classes[colour[v]]++
			for _, u := range g[v].adj[:g[v].n] {
				// 1 and 3 designate the two tentative sides.
				if labels[u] != 1 && labels[u] != 3 {
					continue
				}
				if index[u] != 0 {
					if labels[u] == labels[v] {
						bip = false
					}
					continue
				}
				vertices = append(vertices, u)
				index[u] = len(vertices)
				labels[u] = 4 - labels[v]
			}
		}
		best := 0
		for j, s := range classes {
			if s > classes[best] {
				best = j
			}
		}
		got := 0
		for _, v := range vertices {
			if (bip && labels[v] == 1) || (!bip && colour[v] == best) {
				take[v] = true
				got++
			}
		}
		bound := len(vertices) / 2
		if !bip && got < bound {
			for _, v := range vertices {
				if take[v] {
					continue
				}
				blocked := false
				for _, u := range g[v].adj[:g[v].n] {
					if take[u] {
						blocked = true
						break
					}
				}
				if !blocked {
					take[v] = true
					got++
				}
			}
		}
		if got < bound && len(vertices) <= 64 && *left > 0 {
			var sub conflict
			sub.list = make([]use, len(vertices))
			for j, v := range vertices {
				for _, u := range g[v].adj[:g[v].n] {
					if labels[u]&1 != 0 {
						sub.adj[j] |= 1 << (index[u] - 1)
					}
				}
			}
			if exact, ok := sub.independent(left); ok {
				got = 0
				for j, v := range vertices {
					take[v] = exact&(1<<j) != 0
					if take[v] {
						got++
					}
				}
				bound = got
			}
		}
		size += got
		upper += bound
	}
	return take, size, upper, true
}

// Expand selected two-by-two definitions. Their operands are all
// atoms or retained sums. No selected node requires another selection,
// and each creates two new additions in place of one.
func expandBinary(c circuit, key []int, take []bool) circuit {
	r := start(len(c.out), c.inputs)
	r.lower = c.lower
	first := c.inputs + 1
	keep := make([]id, len(key))
	for i := 1; i < first; i++ {
		keep[i] = id(i)
	}
	dropped := func(x int) bool { return key[x] != 0 && take[key[x]-1] }
	emit := func(x id) id {
		if !dropped(int(x)) {
			return keep[x]
		}
		e := c.sums[int(x)-first]
		return r.add(keep[e.a], keep[e.b])
	}
	for j, e := range c.sums {
		x := first + j
		if !dropped(x) {
			a := emit(e.a)
			b := emit(e.b)
			keep[x] = r.add(a, b)
		}
	}
	for i, x := range c.out {
		r.out[i] = emit(x)
	}
	return r
}
