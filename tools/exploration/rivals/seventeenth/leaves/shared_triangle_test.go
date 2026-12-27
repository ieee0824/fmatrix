package main

import (
	"math/bits"
	"slices"
	"strings"
	"testing"
)

// If every triangle contains both marked vertices u and v, deleting uv
// leaves a triangle-free graph. Pairs of unmarked vertices still have
// distance at most two. Complete to a maximal triangle-free graph. Each
// added edge goes from a mark to a current neighbour of the other mark,
// which becomes a common neighbour. Undo exactly such choices.
func restoreMarkedEdge(parent graph, u, v int, visit func(graph, int)) {
	g := slices.Clone(parent)
	common := g[u] & g[v]
	g.link(u, v)
	all := (1 << len(g)) - 1
	var walk func(int, int)
	walk = func(todo, shared int) {
		if todo == 0 {
			if shared == 0 {
				return
			}
			for i, a := range g {
				near := a | 1<<i
				for x := a; x != 0; x &= x - 1 {
					near |= g[bits.TrailingZeros(uint(x))]
				}
				if near != all {
					return
				}
			}
			visit(g, 1<<u|1<<v)
			return
		}
		i := bits.TrailingZeros(uint(todo))
		next := todo & (todo - 1)
		walk(next, shared+1)
		for _, w := range []int{u, v} {
			g[i] &^= 1 << w
			g[w] &^= 1 << i
			walk(next, shared)
			g.link(i, w)
		}
	}
	walk(common, 0)
}

// Is there any cycle in the unmarked induced graph? Repeated deletion
// of vertices of degree zero or one preserves the answer.
func normalCycle(g graph, marks int) bool {
	live := ((1 << len(g)) - 1) &^ marks
	for {
		last := live
		for x := live; x != 0; x &= x - 1 {
			i := bits.TrailingZeros(uint(x))
			if bits.OnesCount(uint(g[i]&live)) < 2 {
				live &^= 1 << i
			}
		}
		if live == last {
			return live != 0
		}
	}
}

func TestMarkedEdge(t *testing.T) {
	parents := []graph{{0}}
	for n := 2; n <= 13; n++ {
		parents = extendTriangleFree(parents, n)
		if n < 3 {
			continue
		}
		tried := 0
		checked := map[graphID]bool{}
		tree, cyclic := 0, 0
		expected := markedForms(n)
		visit := func(g graph, marks int) {
			tried++
			key := canonical(g, marks)
			if checked[key] {
				return
			}
			checked[key] = true
			pass := meetsPair(pairDemands(g), marks)
			if n <= 9 {
				h := g.prepare()
				s := slices.Clone(h.degree)
				for x := marks; x != 0; x &= x - 1 {
					s[bits.TrailingZeros(uint(x))]--
				}
				if pass != (h.radius(s) <= 2*n-2) {
					t.Fatalf("marked-edge subset rule %v %d", g, marks)
				}
			}
			if !pass {
				return
			}
			if _, known := expected[key]; !known {
				t.Fatal("missing from classification", g, marks, key)
			}
			expected[key] = true
			if normalCycle(g, marks) {
				cyclic++
			} else {
				tree++
			}
		}
		for _, p := range parents {
			for u := range n {
				for v := range u {
					if p[u]>>v&1 == 0 {
						restoreMarkedEdge(p, u, v, visit)
					}
				}
			}
		}
		for key, seen := range expected {
			if !seen {
				t.Errorf("missing marked form n=%d key=%v", n, key[:n])
			}
		}
		t.Log("marked", n, tried, len(checked), tree, cyclic)
	}
}

// Build the affirmative list directly from TRIANGLE.md “4–5, independently
// of the maximal triangle-free expansion and the degree-sum inequalities.
// A/B/C/W denote both marks, first mark, second mark, neither mark.
func markedForms(n int) map[graphID]bool {
	out := map[graphID]bool{}
	words := func(k, p, q int) string {
		return strings.Repeat("A", k) + strings.Repeat("B", p) + strings.Repeat("C", q)
	}
	ordinary := n - 2
	add := func(tags string, edges [][2]int) {
		if len(tags) != ordinary {
			return
		}
		g := make(graph, n)
		g.link(0, 1)
		for i, t := range tags {
			if t == 'A' || t == 'B' {
				g.link(0, i+2)
			}
			if t == 'A' || t == 'C' {
				g.link(1, i+2)
			}
		}
		for _, e := range edges {
			g.link(e[0]+2, e[1]+2)
		}
		out[canonical(g, 3)] = false
	}
	spokes := func(i, lo, hi int) (es [][2]int) {
		for j := lo; j < hi; j++ {
			es = append(es, [2]int{i, j})
		}
		return
	}
	for k := 1; k <= ordinary; k++ {
		for q := 0; q <= 1; q++ {
			p := ordinary - k - q
			if p >= q && min(k, p) <= 1 {
				var edges [][2]int
				if q == 1 {
					edges = spokes(ordinary-1, k, k+p)
				}
				add(words(k, p, q), edges)
			}
			p--
			if p >= q && ((k == 1 && (q == 0 || p == 1)) || (k == 2 && p == 0)) {
				add("W"+words(k, p, q), spokes(0, 1, ordinary))
			}
		}
	}
	add("A"+strings.Repeat("W", ordinary-1), spokes(0, 1, ordinary))
	for q := 3; q < n; q++ {
		// q counts all common neighbours of ordinary points 0,1,
		// including the marks. Any additional path is explicit.
		for _, both := range []bool{false, true} {
			tags := "AB" + strings.Repeat("W", q-1)
			if both {
				tags = "AA" + strings.Repeat("W", q-2)
			}
			j := len(tags)
			edges := append(spokes(0, 2, j), spokes(1, 2, j)...)
			add(tags, edges)
			if both {
				add(tags+"WW", append(edges, [2]int{0, j}, [2]int{j, j + 1}, [2]int{j + 1, 1}))
			} else {
				add(tags+"C", append(edges, [2]int{1, j}))
			}
		}
	}
	// Small double stars, four- and five-cycles, Petersen with one extra edge.
	for _, t := range []struct{ centres, left, right string }{
		{"WW", "A", "A"}, {"WW", "AB", "A"}, {"WW", "A", "BC"}, {"WC", "A", "B"}, {"WC", "AB", "B"},
	} {
		j := 2 + len(t.left)
		e := append(spokes(0, 2, j), spokes(1, j, j+len(t.right))...)
		add(t.centres+t.left+t.right, append(e, [2]int{0, 1}))
	}
	add("BWWCAA", [][2]int{{0, 1}, {1, 2}, {2, 3}, {3, 0}, {1, 4}, {2, 5}})
	cycle := [][2]int{{0, 1}, {1, 2}, {2, 3}, {3, 4}, {4, 0}}
	add("AWBCW", cycle)
	add("WBCBCA", append(cycle, [2]int{0, 5}))
	add("WAWWBCBC", [][2]int{{0, 1}, {0, 2}, {0, 3}, {2, 4}, {2, 5}, {3, 6}, {3, 7}, {4, 7}, {6, 5}})
	return out
}
