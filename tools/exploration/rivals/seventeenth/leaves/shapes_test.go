package main

import (
	"math/bits"
	"slices"
	"testing"
)

// Give a named construction every possible label. Lookup will happen
// only for one representative of each connected unlabelled red graph.
type family map[int]uint64

func (f family) add(g graph, points ...int) {
	relabel(g, func(code int, perm []int) {
		mask := 0
		for _, i := range points {
			mask |= 1 << perm[i]
		}
		f[code] |= 1 << subsetNumber(mask, len(g))
	})
}

// Singletons use the first n bits and unordered pairs the next n(n-1)/2.
func subsetNumber(mask, n int) int {
	i := bits.TrailingZeros(uint(mask))
	if mask&(mask-1) == 0 {
		return i
	}
	j := bits.TrailingZeros(uint(mask & (mask - 1)))
	return n + bits.TrailingZeros(uint(edge(i, j)))
}

func namedConcentrated(n int, visit func(graph, int)) {
	classified(n, func(g graph, z int) {
		if z < n && bits.OnesCount(uint(g[z])) >= 2 {
			visit(g, z)
		}
	})
	a := n - 2
	for _, k := range []int{2, a - 2} {
		if k < 1 || k > a {
			continue
		}
		g := make(graph, n)
		g.join(0, a, a+1)
		g.link(a, n-1)
		for i := range k {
			g.link(i, n-1)
		}
		visit(g, n-1)
	}
	if n >= 4 {
		g := make(graph, n)
		g.join(0, 2, n)
		g.link(2, 3)
		visit(g, 2)
		g.link(0, 1)
		visit(g, 2)
	}
}

// Section 2 allows either centre or leaf on a side of size two.
func treePair(g graph, x, y int) bool {
	centres := []int{}
	for i, adj := range g {
		if bits.OnesCount(uint(adj)) > 1 {
			centres = append(centres, i)
		}
	}
	if len(centres) == 1 {
		return true
	}
	if len(centres) != 2 {
		return false
	}
	a, b := centres[0], centres[1]
	if g[a]>>b&1 == 0 || min(bits.OnesCount(uint(g[a])), bits.OnesCount(uint(g[b]))) != 2 {
		return false
	}
	ok := func(u, v int) bool {
		return u == v || (bits.OnesCount(uint(g[u])) == 2 && g[u]>>v&1 != 0 && v != a && v != b)
	}
	return ok(a, x) && ok(b, y) || ok(a, y) && ok(b, x)
}

func redGraphs(n int, visit func(int, *model)) {
	seen := make([]bool, 1<<(n*(n-1)/2))
	for code := range seen {
		if seen[code] || bits.OnesCount(uint(code)) < n-1 {
			continue
		}
		g := decode(n, code)
		relabel(g, func(mask int, p []int) { seen[mask] = true })
		if h := g.prepare(); h != nil {
			visit(code, h)
		}
	}
}

func TestDeficitFamilies(t *testing.T) {
	for n := 3; n <= 7; n++ {
		f := family{}
		namedConcentrated(n, func(g graph, z int) { f.add(g, z) })
		var singles, trees, okSingles, okTrees int
		redGraphs(n, func(code int, h *model) {
			for x := range n {
				s := slices.Clone(h.degree)
				if s[x] >= 2 {
					s[x] -= 2
					d := h.radius(s)
					singles++
					want := f[code]>>x&1 != 0
					if want != (d <= 2*n-2) || (want && h.twice == 2*n-2 && d != 2*n-3) {
						t.Fatalf("concentrated %v %d %d %v", h.g, x, d, want)
					}
					if want {
						okSingles++
					}
				}
				if h.twice != 2*n-2 {
					continue
				}
				for y := range x {
					s := slices.Clone(h.degree)
					s[x]--
					s[y]--
					d := h.radius(s)
					trees++
					want := treePair(h.g, x, y)
					if want != (d <= 2*n-2) || (want && d != 2*n-2) {
						t.Fatalf("tree %v %d %d %d %v", h.g, x, y, d, want)
					}
					if want {
						okTrees++
					}
				}
			}
		})
		t.Log(n, singles, okSingles, trees, okTrees)
	}
	for n := 8; n <= 11; n++ {
		namedConcentrated(n, func(g graph, z int) {
			h := g.prepare()
			s := slices.Clone(h.degree)
			s[z] -= 2
			if d := h.radius(s); d > 2*n-2 || d != h.closed(s) {
				t.Fatal("larger family", g, z, d)
			}
		})
	}
}
