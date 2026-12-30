package main

// Independent small-instance checks for ORBIT_TWIN_RECT.md.
// No implementation in package orbit is used. The reference code here
// stores the virtual zero row and column explicitly and enumerates pairs.

import (
	"slices"
	"testing"
)

type rectDocUF []int

func rectDocSet(n int) rectDocUF {
	d := make(rectDocUF, n)
	for i := range d {
		d[i] = i
	}
	return d
}

func (d rectDocUF) root(a int) int {
	for d[a] != a {
		d[a] = d[d[a]]
		a = d[a]
	}
	return a
}

func (d rectDocUF) link(a, b int) bool {
	x, y := d.root(a), d.root(b)
	if x == y {
		return false
	}
	d[x] = y
	return true
}

func rectDocAbs(x int64) uint64 {
	return min(uint64(x), uint64(-x))
}

func rectDocMatrix(rows [][]int64) [][]int64 {
	a := make([][]int64, len(rows)+1)
	a[0] = make([]int64, len(rows[0])+1)
	for i, row := range rows {
		a[i+1] = append([]int64{0}, row...)
	}
	return a
}

// Columns j and k witness one split when processing row i.
type rectDocSplit struct{ i, j, k int }

type rectDocShape struct {
	order, parent, demand []int
	after                 [][]int
}

func rectDocRecover(a [][]int64) (rectDocShape, bool) {
	m, n := len(a), len(a[0])
	f := rectDocShape{
		parent: make([]int, m),
		demand: make([]int, m),
		after:  make([][]int, m),
	}
	depth := make([]int, m)
	for i := 1; i < m; i++ {
		f.order = append(f.order, i)
		vals := make(map[uint64]bool)
		for _, v := range a[i] {
			vals[rectDocAbs(v)] = true
		}
		depth[i] = len(vals) - 1
	}
	slices.SortStableFunc(f.order, func(i, j int) int {
		return depth[i] - depth[j]
	})
	before := make([]int, n)
	var history []rectDocSplit
	for _, i := range f.order {
		joined := rectDocSet(n)
		first := make(map[uint64]int)
		for j, x := range a[i] {
			joined.link(j, before[j])
			key := rectDocAbs(x)
			if k, seen := first[key]; seen {
				joined.link(j, k)
			} else {
				first[key] = j
			}
		}
		for _, h := range history {
			if joined.root(h.j) != joined.root(h.k) {
				f.parent[i] = h.i
			}
		}
		next := make([]int, n)
		type pair struct {
			old int
			val uint64
		}
		class := make(map[pair]int)
		for j, x := range a[i] {
			key := pair{before[j], rectDocAbs(x)}
			if k, seen := class[key]; seen {
				next[j] = k
				continue
			}
			next[j], class[key] = j, j
			if j != before[j] {
				history = append(history, rectDocSplit{i, j, before[j]})
				f.demand[i]++
			}
		}
		if f.demand[i] == 0 || f.demand[i] != depth[i]-depth[f.parent[i]] {
			return f, false
		}
		f.after[i], before = next, next
	}
	return f, len(history) == n-1
}

// An edge either leaves all signs free or fixes every incoming
// sign strictly below its owner. The sign on a zero-parent edge is +.
type rectDocArc struct {
	j, k  int
	locks []int8
}

func rectDocEdges(a [][]int64, f rectDocShape) [][]rectDocArc {
	edges := make([][]rectDocArc, len(a))
	for k := range a[0] {
		for j := k + 1; j < len(a[0]); j++ {
			owner := 0
			for _, i := range f.order {
				if rectDocAbs(a[i][j]) != rectDocAbs(a[i][k]) {
					owner = i
					break
				}
			}
			if owner == 0 {
				panic("columns not separated")
			}
			for _, sign := range []int64{1, -1} {
				if k == 0 && sign < 0 {
					continue
				}
				delta := make([]int64, len(a))
				for i := range a {
					delta[i] = a[i][j] - sign*a[i][k]
				}
				ok := true
				var locks []int8
				for h := 1; h < len(a); h++ {
					if h == owner {
						continue
					}
					z, p := delta[h], delta[f.parent[h]]
					if rectDocAbs(z) != rectDocAbs(p) {
						ok = false
						break
					}
					if z != -z {
						if locks == nil {
							locks = make([]int8, len(a))
						}
						locks[h] = 1
						if z != p {
							locks[h] = -1
						}
					}
				}
				if ok {
					edges[owner] = append(edges[owner], rectDocArc{j, k, locks})
				}
			}
		}
	}
	return edges
}

func rectDocCompatible(locks, signs []int8) bool {
	if locks == nil {
		return true
	}
	if signs == nil {
		return false
	}
	for h, s := range locks {
		if s != 0 && s != signs[h] {
			return false
		}
	}
	return true
}

// Contraction by the post-split classes. Edges with k=0 occur first,
// so the forest maximizes the number of links to the virtual root.
func rectDocBest(a [][]int64) (lower, cost int, ok bool) {
	f, ok := rectDocRecover(a)
	if !ok {
		return 0, 0, false
	}
	edges := rectDocEdges(a, f)
	local := func(i int, signs []int8) int {
		cc := rectDocSet(len(a[0]))
		roots, count := 0, 0
		for _, e := range edges[i] {
			if rectDocCompatible(e.locks, signs) && cc.link(f.after[i][e.j], f.after[i][e.k]) {
				count++
				if e.k == 0 {
					roots++
				}
			}
		}
		if count < f.demand[i] {
			return -1
		}
		return roots
	}
	children := make([][]int, len(a))
	rowLinks := 0
	for i := 1; i < len(a); i++ {
		p := f.parent[i]
		children[p] = append(children[p], i)
		if p != 0 {
			rowLinks++
		}
	}
	plus := func(x, y int) int {
		if x < 0 || y < 0 {
			return -1
		}
		return x + y
	}
	var forced func(int, []int8) int
	forced = func(i int, signs []int8) int {
		result := local(i, signs)
		for _, h := range children[i] {
			result = plus(result, forced(h, signs))
		}
		return result
	}
	best := make([]int, len(a))
	for pos := len(f.order) - 1; pos >= 0; pos-- {
		i := f.order[pos]
		best[i] = local(i, nil)
		for _, h := range children[i] {
			best[i] = plus(best[i], best[h])
		}
		for _, edge := range edges[i] {
			if edge.locks != nil {
				best[i] = max(best[i], forced(i, edge.locks))
			}
		}
	}
	roots := 0
	for _, i := range children[0] {
		roots = plus(roots, best[i])
	}
	if roots < 0 {
		return 0, 0, false
	}
	single := 0
	for j := 1; j < len(a[0]); j++ {
		keys := make(map[uint64]bool)
		for i := range a {
			keys[rectDocAbs(a[i][j])] = true
		}
		if len(keys) == 2 {
			single++
		}
	}
	base := 3*(len(a[0])-1) + rowLinks
	return base - single, base - roots, true
}

// Independent exhaustive oracle. A signed parent index directly
// encodes the transform, with no use of partitions or witness pairs.
func rectDocTrees(n int) [][]int {
	var list [][]int
	p := make([]int, n+1)
	var add func(int)
	add = func(i int) {
		if i > n {
			list = append(list, slices.Clone(p))
			return
		}
		for j := -n; j <= n; j++ {
			x := max(j, -j)
			for 0 < x && x < i {
				x = max(p[x], -p[x])
			}
			if x != i {
				p[i] = j
				add(i + 1)
			}
		}
	}
	add(1)
	return list
}

func rectDocPrice(a [][]int64, row, col []int) (int, bool) {
	value := func(i, j int) int64 {
		x := a[max(i, -i)][max(j, -j)]
		if (i < 0) != (j < 0) {
			x = -x
		}
		return x
	}
	price := 0
	var rowCount, colCount, depth [4]int
	for i := 1; i < len(row); i++ {
		p := row[i]
		if p != 0 {
			price++
		}
		// Count magnitudes directly, without sharing any class IDs.
		for j := 1; j < len(col); j++ {
			first := a[i][j] != 0
			for h := 1; h < j; h++ {
				if a[i][j] == a[i][h] || a[i][j] == -a[i][h] {
					first = false
				}
			}
			if first {
				depth[i]++
			}
			q := col[j]
			z := value(i, j) - value(p, j) - value(i, q) + value(p, q)
			if z != 0 {
				price += 2
				rowCount[i]++
				colCount[j]++
			}
		}
	}
	good := true
	for j := 1; j < len(col); j++ {
		if col[j] != 0 {
			price++
		}
		if colCount[j] != 1 {
			good = false
		}
	}
	for i := 1; i < len(row); i++ {
		p := max(row[i], -row[i])
		if rowCount[i] == 0 || depth[i] != depth[p]+rowCount[i] {
			good = false
		}
	}
	return price, good
}

func TestTwinRectAllTwoByThree(t *testing.T) {
	rows, cols := rectDocTrees(2), rectDocTrees(3)
	if len(rows) != 5 || len(cols) != 49 {
		t.Fatal("signed tree counts", len(rows), len(cols))
	}
	for _, tc := range []struct {
		digits                []int64
		total, certified, hit int
	}{
		{[]int64{0, 1, 2}, 729, 72, 192},
		{[]int64{0, 1, -1, 2}, 4096, 288, 1104},
		{[]int64{0, 1 << 62, -1 << 62, -1 << 63}, 4096, 288, 1104},
	} {
		a := rectDocMatrix([][]int64{{0, 0, 0}, {0, 0, 0}})
		certified, hit := 0, 0
		for number := 0; number < tc.total; number++ {
			x := number
			for i := 1; i <= 2; i++ {
				for j := 1; j <= 3; j++ {
					a[i][j] = tc.digits[x%len(tc.digits)]
					x /= len(tc.digits)
				}
			}
			const inf = 1000
			all, restricted := inf, inf
			for _, p := range rows {
				for _, q := range cols {
					v, ok := rectDocPrice(a, p, q)
					all = min(all, v)
					if ok {
						restricted = min(restricted, v)
					}
				}
			}
			lo, cost, ok := rectDocBest(a)
			if ok != (restricted < inf) || ok && (cost != restricted || lo > all || 2*cost > 3*all) {
				t.Fatalf("A=%v lower=%d returned=%d ok=%v unrestricted=%d restricted=%d", a, lo, cost, ok, all, restricted)
			}
			if ok {
				hit++
				if lo == cost {
					certified++
				}
			}
		}
		if hit != tc.hit || certified != tc.certified {
			t.Fatal(tc, hit, certified)
		}
		t.Log(tc.total, hit, certified)
	}
}

func TestTwinRectSignConflict(t *testing.T) {
	// The two virtual root arcs available to the first row require
	// opposite signs on the third row, except in the last two cases.
	const low int64 = -1 << 63
	for _, tc := range []struct {
		first, third int64
		ok           bool
	}{
		{6, -6, false},
		{-6, -6, true},
		{low, low, true},
	} {
		a := rectDocMatrix([][]int64{
			{tc.first, 1, -1, -1},
			{0, 0, 0, -5},
			{tc.third, 1, 3, 3},
		})
		lo, cost, ok := rectDocBest(a)
		if ok != tc.ok || ok && (lo != 11 || cost != 11) {
			t.Fatal(tc, lo, cost, ok)
		}
	}
}

func TestTwinRectSharpFamily(t *testing.T) {
	for m := 2; m <= 7; m++ {
		for b := 2; b <= 8; b++ {
			n := m * b
			a := make([][]int64, m+1)
			for i := range a {
				a[i] = make([]int64, n+1)
				for j := 1; j <= n; j++ {
					if 0 < i && i <= 1+(j-1)%m {
						a[i][j] = int64(1 + (j-1)/m)
					}
				}
			}
			lo, cost, ok := rectDocBest(a)
			if !ok || lo != 2*n || cost != 3*n-b {
				t.Fatal(m, b, lo, cost, ok)
			}
			// Reverse the row path, leave all columns at the root.
			nnz := 0
			for i := 1; i <= m; i++ {
				for j := 1; j <= n; j++ {
					v := a[i][j]
					if i < m {
						v -= a[i+1][j]
					}
					if v != 0 {
						nnz++
					}
				}
			}
			if nnz != n || 2*nnz+m-1 >= cost {
				t.Fatal(m, b, nnz, cost)
			}
		}
	}
}
