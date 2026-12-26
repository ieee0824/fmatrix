package levels

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func tokenBFS(g *Graph) ([]int, int) {
	n, r := len(g.adj), len(g.dist)
	masks := make([]int, n)
	for i, row := range g.adj {
		for _, j := range row {
			masks[i] |= 1 << j
		}
	}
	d := make([]int, 1<<n)
	for i := range d {
		d[i] = -1
	}
	q := []int{1<<r - 1}
	d[q[0]] = 0
	for i := 0; i < len(q); i++ {
		x := q[i]
		for a := x; a != 0; a &= a - 1 {
			y := x ^ (a & -a)
			for b := masks[bits.TrailingZeros(uint(a))] &^ x; b != 0; b &= b - 1 {
				z := y | (b & -b)
				if d[z] < 0 {
					d[z] = 1 + d[x]
					q = append(q, z)
				}
			}
		}
	}
	return d, d[q[len(q)-1]]
}

func compare(t *testing.T, g *Graph, independent bool) {
	t.Helper()
	const limit = 1 << 18
	d, opt := tokenBFS(g)
	test := func(v Result, err error) int {
		if err != nil {
			t.Fatal(err, g.adj)
		}
		y := 0
		for _, j := range v.Target {
			y |= 1 << j
		}
		if v.Depth > d[y] || len(v.Target) != len(g.dist) || bits.OnesCount(uint(y)) != len(g.dist) ||
			v.Exact && (v.Depth != opt || d[y] != opt) || slices.Min(v.Potentials) != 0 {
			t.Fatal("bad target", g.adj, len(g.dist), v, opt, d[y])
		}
		return v.Depth
	}
	exact := test(g.Ideals(-1, limit))
	clipped := test(g.Ideals(2, limit))
	if count, err := stateCount(g.diameter+1, len(g.dist), limit); err == nil && count <= 4000 {
		if test(g.Levels(-1, limit)) != exact {
			t.Fatal("rectangular heights")
		}
	}
	if test(g.Levels(2, limit)) != clipped {
		t.Fatal("restricted transform")
	}
	if independent {
		if test(g.Nested(limit)) != exact {
			t.Fatal("nested chain", g.adj)
		}
		if test(g.Independent(limit)) != clipped {
			t.Fatal("independent bound", g.adj)
		}
	} else {
		if _, err := g.Independent(limit); err != ErrBlueEdge {
			t.Fatal("independent accepted blue edge")
		}
		if _, err := g.Nested(limit); err != ErrBlueEdge {
			t.Fatal("nested accepted blue edge")
		}
	}
}

func TestAllThroughFive(t *testing.T) {
	expected := []int{0, 1, 1, 4, 38, 728, 26704}
	for n := 1; n <= 6; n++ {
		var pairs [][2]int
		for i := 0; i < n; i++ {
			for j := i + 1; j < n; j++ {
				pairs = append(pairs, [2]int{i, j})
			}
		}
		seen := 0
		for mask := 0; mask < 1<<len(pairs); mask++ {
			var edges [][2]int
			for b := mask; b != 0; b &= b - 1 {
				edges = append(edges, pairs[bits.TrailingZeros(uint(b))])
			}
			for r := 1; r <= n; r++ {
				if n == 6 && r != 3 {
					continue
				}
				g, err := New(n, r, edges)
				if err == ErrGraph {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				indep := true
				for _, edge := range edges {
					if edge[0] >= r {
						indep = false
					}
				}
				compare(t, g, indep)
				seen++
			}
		}
		want := expected[n]
		if n < 6 {
			want *= n
		}
		if seen != want {
			t.Fatal("exhaustive count", n, seen, want)
		}
		t.Log(n, seen)
	}
}

func TestUnevenLayers(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261227, 3))
	for k := 0; k < 140; k++ {
		r := 1 + rng.IntN(6)
		n := r + 1 + rng.IntN(8)
		indep := k%2 == 0
		edges := make([][2]int, 0, n)
		for i := 1; i < n; i++ {
			cap := i
			if indep {
				cap = min(cap, r)
			}
			edges = append(edges, [2]int{i, rng.IntN(cap)})
			if rng.IntN(3) == 0 {
				edges = append(edges, [2]int{i, rng.IntN(cap)})
			}
		}
		if !indep && n-r >= 2 {
			edges = append(edges, [2]int{n - 1, n - 2})
		} else {
			indep = true
		}
		g, err := New(n, r, edges)
		if err != nil {
			t.Fatal(err)
		}
		compare(t, g, indep)
	}
	// A path with blue interior vertices: h=2 cannot see the whole
	// score. This also exercises a clipped layer and the linear tail.
	g, _ := New(10, 2, [][2]int{{0, 2}, {2, 3}, {3, 4}, {4, 5}, {5, 6}, {6, 7}, {7, 8}, {8, 9}, {9, 1}})
	compare(t, g, false)
	if a, _ := g.Levels(2, 50); a.Exact {
		t.Fatal("artificial span marked exact")
	}
	g, _ = New(11, 6, [][2]int{{0, 6}, {6, 1}, {1, 7}, {7, 2}, {2, 8}, {8, 3}, {3, 9}, {9, 4}, {4, 10}, {10, 5}})
	compare(t, g, true)
	a, _ := g.Independent(100)
	b, _ := g.Nested(1000)
	if a.Exact || a.Depth >= b.Depth {
		t.Fatal("expected strict gap", a, b)
	}
}

func TestBudgetsAndWideHeights(t *testing.T) {
	for _, e := range [][][2]int{nil, {{1, 1}}, {{1, 2}}, {{-1, 0}}} {
		if _, err := New(2, 1, e); err != ErrGraph {
			t.Fatal("graph check", e)
		}
	}
	g, _ := New(2, 1, [][2]int{{0, 1}})
	if _, e := g.Levels(0, 0); e != ErrBudget {
		t.Fatal(e)
	}
	if _, e := g.Ideals(0, 0); e != ErrBudget {
		t.Fatal(e)
	}
	if _, e := g.Independent(1); e != ErrBudget {
		t.Fatal(e)
	}
	if _, e := g.Nested(2); e != ErrBudget {
		t.Fatal(e)
	}
	var edges [][2]int
	edges = append(edges, [2]int{0, 2})
	for i := 2; i < 260; i++ {
		edges = append(edges, [2]int{i, i + 1})
	}
	edges = append(edges, [2]int{260, 1})
	g, _ = New(261, 2, edges)
	if _, e := g.Ideals(-1, 520); e != ErrBudget {
		t.Fatal(e)
	}
	x, err := g.Ideals(-1, 521)
	if err != nil || x.Depth != 259 || x.Span != 260 || !x.Exact {
		t.Fatal(x, err)
	}
	if _, e := g.Levels(-1, 521); e != ErrBudget {
		t.Fatal(e)
	}
}

func TestSixAndSeven(t *testing.T) {
	// Two red hubs, four peripheral roots, and 0..2 additional
	// blue vertices incident to both hubs. Edges for m=17 omit one
	// ordinary leaf. No use of the lower bounds in this check.
	for m := 17; m <= 20; m++ {
		e := [][2]int{{0, 1}}
		for i := 2; i < 6; i++ {
			e = append(e, [2]int{0, i}, [2]int{1, i})
		}
		v := 6
		for i, x := range []int{5, 5, 2, 2, 2, 2} {
			for range x {
				if v == m+6 {
					break
				}
				e = append(e, [2]int{i, v})
				v++
			}
		}
		for ; v < m+6; v++ {
			e = append(e, [2]int{0, v}, [2]int{1, v})
		}
		g, err := New(v, 6, e)
		if err != nil || len(e) != []int{26, 27, 29, 31}[m-17] {
			t.Fatal(m, err)
		}
		for _, solve := range []func(int) (Result, error){g.Independent, g.Nested, func(l int) (Result, error) { return g.Levels(-1, l) }, func(l int) (Result, error) { return g.Ideals(-1, l) }} {
			got, err := solve(1000)
			if err != nil || !got.Exact || got.Depth != 10 {
				t.Fatal(m, got, err)
			}
		}
	}
	e := [][2]int{}
	part := []int{0, 0, 0, 1, 1, 2, 3}
	v := 7
	for i, p := range part {
		for j := 0; j < i; j++ {
			if p != part[j] {
				e = append(e, [2]int{i, j})
			}
		}
		for range []int{3, 3, 3, 5, 5, 6, 6}[i] {
			e = append(e, [2]int{i, v})
			v++
		}
	}
	g, err := New(v, 7, e)
	if err != nil || len(e) != 48 || v != 38 {
		t.Fatal(err)
	}
	states, err := g.heightSet(g.diameter, 141)
	if err != nil || len(states) != 141 {
		t.Fatal("normalized heights", len(states), err)
	}
	if _, err := g.heightSet(g.diameter, 140); err != ErrBudget {
		t.Fatal("accepted too small a budget", err)
	}
	a, _ := g.Levels(-1, 3000)
	b, _ := g.Ideals(-1, 3000)
	c, _ := g.Independent(3000)
	d, _ := g.Nested(3000)
	for _, result := range []Result{a, b, c, d} {
		if result.Depth != 12 || !result.Exact {
			t.Fatal("exceptional graph", result)
		}
	}
}

func TestLongParallelPaths(t *testing.T) {
	// Two poles and internally disjoint paths of lengths 2,2,3,3.
	// The first two solvers use the actual three-level span. The
	// two-height solver alone does not certify the upper bound.
	edges := [][2]int{{0, 2}, {1, 2}, {0, 3}, {1, 3}, {0, 4}, {4, 5}, {5, 1}, {0, 6}, {6, 7}, {7, 1}}
	v := 8
	for i, x := range []int{3, 3, 2, 2, 2, 2, 2, 2} {
		for range x {
			edges = append(edges, [2]int{i, v})
			v++
		}
	}
	g, e := New(v, 8, edges)
	if e != nil || v != 26 || len(edges) != 28 || g.diameter != 3 {
		t.Fatal(e)
	}
	a, _ := g.Levels(-1, 65536)
	b, _ := g.Ideals(-1, 65536)
	c, _ := g.Nested(65536)
	d, _ := g.Independent(65536)
	for _, v := range []Result{a, b, c} {
		if v.Depth != 15 || !v.Exact {
			t.Fatal(v)
		}
	}
	if d.Exact || d.Depth != 14 {
		t.Fatal(d)
	}
	// Take root 4 itself, its two leaves, both leaves of root 5
	// and the three leaves of 0. Their height sum is 26, versus
	// 11 initially: no 14-step construction can suffice.
	potential := []int{2, 1, 1, 1, 3, 2, 1, 0}
	for _, e := range edges {
		if e[1] < 8 {
			delta := potential[e[0]] - potential[e[1]]
			if delta > 1 || delta < -1 {
				t.Fatal("invalid height")
			}
		}
	}
	start, goal := 0, 0
	for i, h := range potential {
		start += h
		if i == 4 {
			goal += h
		}
	}
	for _, edge := range edges {
		if edge[1] >= 8 && (edge[0] == 0 || edge[0] == 4 || edge[0] == 5) {
			goal += potential[edge[0]] + 1
		}
	}
	if goal != 26 || start != 11 || goal-start != a.Depth {
		t.Fatal("height witness", start, goal)
	}
	t.Log("depth and one witness", a, "span-two lower bound", d.Depth)
}
