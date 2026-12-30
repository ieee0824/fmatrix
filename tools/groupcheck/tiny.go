package main

import (
	"slices"

	"fmatrix/orbit"
)

// The graphs are small. List every labeled tree directly and keep
// one index into a triangular list per edge. No MST search here.
type tinyTree struct {
	links int
	edges []int
}

func tinyTrees(n int) []tinyTree {
	var trees []tinyTree
	var edges []int
	parent := make([]int, n+1)
	var gen func(int)
	gen = func(v int) {
		if v <= n {
			for p := 0; p <= n; p++ {
				if p != v {
					parent[v] = p
					gen(v + 1)
				}
			}
			return
		}
		w := 0
		edges = edges[:0]
		for j := 1; j <= n; j++ {
			u := j
			for step := 0; step < n && u != 0; step++ {
				u = parent[u]
			}
			if u != 0 {
				return
			}
			if parent[j] != 0 {
				w++
			}
			a, b := min(j, parent[j]), max(j, parent[j])
			edges = append(edges, b*(b-1)/2+a)
		}
		trees = append(trees, tinyTree{w, slices.Clone(edges)})
	}
	gen(1)
	return trees
}

func tinyGroups(m int) [][]int {
	var out [][]int
	p := make([]int, m)
	var visit func(int, int)
	visit = func(at, groups int) {
		if at == m {
			out = append(out, slices.Clone(p))
			return
		}
		for i := 0; i <= groups; i++ {
			p[at] = i
			visit(at+1, max(i+1, groups))
		}
	}
	visit(0, 0)
	return out
}

func tinyPrice(a []int64, m, n int, lab []int, no bool, edges []int) {
	for v := 1; v <= n; v++ {
		for u := 0; u < v; u++ {
			best := m
			for _, sign := range []int64{1, -1} {
				if sign < 0 && (no || u == 0) {
					continue
				}
				// For digits {0,1,2}, the signed difference is in [-2,4].
				var cnt [5][7]int
				var hits [5]int
				total := m
				for g := range hits {
					cnt[g][2] = 1
					hits[g] = 1
				}
				for i, g := range lab {
					x := a[i*n+v-1]
					if u != 0 {
						x -= sign * a[i*n+u-1]
					}
					cnt[g][x+2]++
					if cnt[g][x+2] > hits[g] {
						hits[g]++
						total--
					}
				}
				best = min(best, total)
			}
			edges[v*(v-1)/2+u] = 2 * best
		}
	}
}

type exactCount struct {
	m, n, base                                                                        int
	no                                                                                bool
	trees                                                                             []tinyTree
	groups                                                                            [][]int
	matrices, edgeExact, rowExact, linksExact, linkGains, linksAtK                    int
	groupExact, groupAttained, combined, independentGain, greedyExact                 int
	oldCombined, markExact, weightedExact, sizeBasic, sizeRoot, sizeExact, jointExact int
	markAtK, weightedAtK, sizeAtK, jointAtK, oldGapAtK, jointGapAtK, oldGap, jointGap int
}

func (c *exactCount) check(a []int64) {
	m, n := c.m, c.n
	ceiling := 2*m*n + n
	exact := make([]int, n)
	for i := range exact {
		exact[i] = ceiling
	}
	edges := make([]int, n*(n+1)/2)
	for _, lab := range c.groups {
		tinyPrice(a, m, n, lab, c.no, edges)
		for _, t := range c.trees {
			cost := t.links
			for _, j := range t.edges {
				cost += edges[j]
			}
			exact[t.links] = min(exact[t.links], cost)
		}
	}
	target := slices.Min(exact)
	q, err := orbit.GroupBound(a, m, n, c.no)
	must(err)
	p := allBounds(a, m, n, c.no, exact, func(v prices, y int) {
		if v.links == y {
			c.linksAtK++
		}
		if v.mark == y {
			c.markAtK++
		}
		if v.weighted == y {
			c.weightedAtK++
		}
		if v.size == y {
			c.sizeAtK++
		}
		if v.joint == y {
			c.jointAtK++
		}
		if m <= 4 && v.size != y {
			panic("size relaxation not tight on <=4 rows")
		}
		c.oldGapAtK += y - v.links
		c.jointGapAtK += y - v.joint
	})
	row, edge, full := p.row, p.edge, p.links
	if q.EdgeLower != edge || q.Lower < edge || q.Lower > target || q.Upper < target {
		panic("bad free-group price")
	}
	tree, err := orbit.CompileGroups(a, m, n, nil, 0, orbit.Options{Search: orbit.Exact, Objective: orbit.Arithmetic, NoSigns: c.no})
	must(err)
	h, err := tree.GreedyGroups(a, 25)
	must(err)
	r, err := orbit.CompileGroups(a, m, n, h.Labels, h.Groups, orbit.Options{Search: orbit.Exact, Objective: orbit.Arithmetic, NoSigns: c.no})
	must(err)
	z := r.Stats().Price
	if z > h.Upper || z < target {
		panic("bad greedy upper bound")
	}
	c.matrices++
	if edge == target {
		c.edgeExact++
	}
	if row == target {
		c.rowExact++
	}
	if full == target {
		c.linksExact++
	}
	if full > edge {
		c.linkGains++
	}
	if full > max(row, edge) {
		c.independentGain++
	}
	if q.Exact {
		c.groupExact++
	}
	if q.Upper == target {
		c.groupAttained++
	}
	if z == target {
		c.greedyExact++
	}
	if max(full, q.Lower) == min(z, q.Upper) {
		c.oldCombined++
	}
	if max(p.joint, q.Lower) == min(z, q.Upper) {
		c.combined++
	}
	if p.mark == target {
		c.markExact++
	}
	if p.weighted == target {
		c.weightedExact++
	}
	if p.basic == target {
		c.sizeBasic++
	}
	if p.root == target {
		c.sizeRoot++
	}
	if p.size == target {
		c.sizeExact++
	}
	if p.joint == target {
		c.jointExact++
	}
	c.oldGap += target - p.links
	c.jointGap += target - p.joint
}

func (c *exactCount) run() {
	m, n := c.m, c.n
	if m < 1 || n < 1 || m > 5 || n > 4 || c.base < 2 || c.base > 3 {
		panic("tiny dimensions")
	}
	c.groups = tinyGroups(m)
	c.trees = tinyTrees(n)
	rows := 1
	for range n {
		rows *= c.base
	}
	a := make([]int64, m*n)
	var gen func(int, int)
	gen = func(i, lo int) {
		if i == m {
			c.check(a)
			return
		}
		for v := lo; v < rows; v++ {
			word := v
			for j := range n {
				a[i*n+j] = int64(word % c.base)
				word /= c.base
			}
			gen(i+1, v)
		}
	}
	gen(0, 0)
}

func tiny(w *writer) {
	w.row("rows", "cols", "alphabet", "no_signs", "trees", "partitions", "matrices",
		"edge_exact", "row_exact", "links_exact", "links_gain", "joint_gain", "links_at_k",
		"group_proved", "group_attained", "greedy_attained", "combined_proved",
		"old_combined", "mark_exact", "weighted_exact", "size_basic", "size_root", "size_exact", "joint_exact",
		"mark_at_k", "weighted_at_k", "size_at_k", "joint_at_k", "old_gap_at_k", "joint_gap_at_k", "old_gap", "joint_gap")
	for _, size := range [][3]int{{4, 3, 2}, {5, 3, 2}, {4, 4, 2}, {3, 3, 3}} {
		for _, no := range []bool{false, true} {
			c := exactCount{m: size[0], n: size[1], base: size[2], no: no}
			c.run()
			w.row(c.m, c.n, c.base, c.no, len(c.trees), len(c.groups), c.matrices,
				c.edgeExact, c.rowExact, c.linksExact, c.linkGains, c.independentGain, c.linksAtK,
				c.groupExact, c.groupAttained, c.greedyExact, c.combined,
				c.oldCombined, c.markExact, c.weightedExact, c.sizeBasic, c.sizeRoot, c.sizeExact, c.jointExact,
				c.markAtK, c.weightedAtK, c.sizeAtK, c.jointAtK, c.oldGapAtK, c.jointGapAtK, c.oldGap, c.jointGap)
			w.flush()
		}
	}
}
