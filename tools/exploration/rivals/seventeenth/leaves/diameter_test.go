package main

import (
	"math/bits"
	"os"
	"slices"
	"testing"
)

// The first popcount(mark) places are reserved for marked vertices. The
// initial partition (mark, degree) is invariant. Individualize the first
// cell, refine every other cell by adjacency to that vertex and retain
// the least resulting upper triangle. Thus two labelled inputs have
// the same key exactly when they are isomorphic with the same marks.
// This routine is used only for equal n and equal numbers of marks.
type graphID [16]uint16

func canonical(g graph, mark int) graphID {
	n := len(g)
	var in [32]int
	for v, adj := range g {
		k := bits.OnesCount(uint(adj))
		if mark>>v&1 == 0 {
			k += n
		}
		in[k] |= 1 << v
	}
	type cells [16]int
	var initial cells
	i := 0
	for _, subset := range in {
		if subset != 0 {
			initial[i] = subset
			i++
		}
	}
	var best, curr graphID
	best[0] = ^uint16(0)
	var rec func(cells, int)
	rec = func(parts cells, depth int) {
		if depth == n-1 {
			if slices.Compare(curr[:], best[:]) < 0 {
				best = curr
			}
			return
		}
		for candidates := parts[0]; candidates != 0; {
			v := bits.TrailingZeros(uint(candidates))
			candidates &^= 1 << v
			// A transposition of twins fixes every other vertex.
			for x := candidates; x != 0; x &= x - 1 {
				u := bits.TrailingZeros(uint(x))
				if (g[u]^g[v])&^((1<<v)|(1<<u)) == 0 {
					candidates &^= 1 << u
				}
			}
			var next cells
			k := 0
			var row uint16
			for _, cell := range parts {
				if cell == 0 {
					break
				}
				rest := cell &^ (1 << v)
				if z := rest &^ g[v]; z != 0 {
					next[k] = z
					k++
					row <<= bits.OnesCount(uint(z))
				}
				if z := rest & g[v]; z != 0 {
					next[k] = z
					k++
					amount := bits.OnesCount(uint(z))
					row = row<<amount | ((1 << amount) - 1)
				}
			}
			curr[depth] = row
			if slices.Compare(curr[:depth+1], best[:depth+1]) <= 0 {
				rec(next, depth+1)
			}
		}
	}
	rec(initial, 0)
	return best
}

// Generate all unlabelled graphs, including disconnected parents. A
// minimum-degree vertex can always be deleted, even if it is a cut vertex.
// Keep one representative for each full canonical code (no hash truncation).
func extend(all []graph, n int) []graph {
	seen := make(map[graphID]struct{})
	var result []graph
	g := make(graph, n)
	for _, p := range all {
		for mask := 0; mask < 1<<(n-1); mask++ {
			d := bits.OnesCount(uint(mask))
			valid := true
			for i, adj := range p {
				g[i] = adj | ((mask >> i & 1) << (n - 1))
				if bits.OnesCount(uint(g[i])) < d {
					valid = false
					break
				}
			}
			if !valid {
				continue
			}
			g[n-1] = mask
			key := canonical(g, 0)
			if _, ok := seen[key]; !ok {
				seen[key] = struct{}{}
				result = append(result, slices.Clone(g))
			}
		}
	}
	return result
}

// Independently count all orbits by averaging the number of fixed edge
// subsets over vertex permutations. A fixed edge subset is a union of
// orbits of unordered pairs. Up to order 9 the sum fits uint64.
func orbitCount(n int) int {
	var p [10]int
	var fixed, permutations uint64
	var walk func(int, int)
	walk = func(start, free int) {
		if free != 0 {
			for x := free; x != 0; x &= x - 1 {
				p[start] = bits.TrailingZeros(uint(x))
				walk(start+1, free&^(1<<p[start]))
			}
			return
		}
		index := func(a, b int) uint64 {
			if a < b {
				a, b = b, a
			}
			return 1 << (a*(a-1)/2 + b)
		}
		var seen uint64
		orbits := 0
		for i := range n {
			for j := range i {
				bit := index(i, j)
				if seen&bit != 0 {
					continue
				}
				orbits++
				for u, v := i, j; bit&seen == 0; {
					seen |= bit
					u, v = p[u], p[v]
					bit = index(u, v)
				}
			}
		}
		fixed += 1 << orbits
		permutations++
	}
	walk(0, (1<<n)-1)
	return int(fixed / permutations)
}

// The five families in SHAPE, with u=0 and v=1 except where noted.
func diameterThree(n int, visit func(graph, int, int)) {
	if n < 4 {
		return
	}
	// Adjacent centres with private leaves and possibly common neighbours.
	for k := 0; k <= n-4; k++ {
		a, b := 1, n-3-k
		if k > 0 && b != 1 {
			continue
		}
		g := make(graph, n)
		g.link(0, 1)
		g.join(0, 2, 2+k)
		for i := range a {
			g.link(0, 2+k+i)
		}
		for i := range b {
			g.link(1, 2+k+a+i)
		}
		visit(g, 0, 1)
	}
	// The two centres have distance two. The marked pair either
	// consists of both centres or of one centre and a pendant vertex.
	for k := 1; k <= n-3; k++ {
		a := n - 2 - k
		if min(a, k) != 1 {
			continue
		}
		g := make(graph, n)
		g.join(0, 2, 2+k)
		for i := 2 + k; i < n; i++ {
			g.link(0, i)
		}
		visit(g, 0, 1)
		if a == 1 {
			visit(g, 1, n-1)
		}
	}
	if n == 7 || n == 8 {
		// 0,1,2,3,4,5,6,7 = u,v,a,a',b,b',c,d.
		g := make(graph, n)
		for _, e := range [][2]int{{0, 2}, {0, 3}, {1, 4}, {1, 5}} {
			g.link(e[0], e[1])
		}
		extra := [][2]int{{2, 5}, {3, 4}, {3, 5}, {2, 6}, {4, 6}}
		if n == 8 {
			extra = [][2]int{{2, 4}, {4, 6}, {6, 7}, {7, 2}, {3, 6}, {5, 7}, {3, 5}}
		}
		for _, e := range extra {
			g.link(e[0], e[1])
		}
		visit(g, 0, 1)
	}
}

func TestDistantPairs(t *testing.T) {
	hi := 8
	if os.Getenv("FMATRIX_NINE") == "1" {
		hi = 9
	}
	all := []graph{{0}}
	for n := 2; n <= hi; n++ {
		all = extend(all, n)
		if want := orbitCount(n); len(all) != want {
			t.Fatalf("n=%d got %d orbits, want %d", n, len(all), want)
		}
		if n < 4 {
			continue
		}
		expected := map[graphID]bool{}
		diameterThree(n, func(g graph, x, y int) { expected[canonical(g, 1<<x|1<<y)] = false })
		var connected, tested, ok int
		for _, g := range all {
			h := g.prepare()
			if h == nil {
				continue
			}
			connected++
			if h.far == 0 {
				continue
			}
			for i := range n {
				for j := range i {
					s := slices.Clone(h.degree)
					s[i]--
					s[j]--
					tested++
					d := h.radius(s)
					if d > 2*n-2 {
						continue
					}
					ok++
					key := canonical(g, 1<<i|1<<j)
					if _, exists := expected[key]; !exists || d != 2*n-2 {
						t.Fatalf("unexpected H=%v i=%d j=%d d=%d", g, i, j, d)
					}
					expected[key] = true
				}
			}
		}
		for key, seen := range expected {
			if !seen {
				t.Fatalf("no witness for n=%d key=%v", n, key)
			}
		}
		t.Log(n, len(all), connected, tested, ok, len(expected))
	}
	for n := hi + 1; n <= 11; n++ {
		diameterThree(n, func(g graph, x, y int) {
			h := g.prepare()
			s := slices.Clone(h.degree)
			s[x]--
			s[y]--
			if h.far == 0 || h.radius(s) != 2*n-2 {
				t.Fatal("larger witness", g, x, y)
			}
		})
	}
}
