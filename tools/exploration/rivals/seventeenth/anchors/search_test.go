package main

import (
	"math/bits"
	"testing"
)

func allGraphs(n int, visit func(*graph, int)) {
	var g graph
	var generate func(int, int, int)
	generate = func(i, j, used int) {
		if used > n+3 {
			return
		}
		if i == n {
			if used >= n-1 {
				visit(&g, used)
			}
			return
		}
		if j == i {
			generate(i+1, 0, used)
			return
		}
		generate(i, j+1, used)
		g[i] |= 1 << j
		g[j] |= 1 << i
		generate(i, j+1, used+1)
		g[i] &^= 1 << j
		g[j] &^= 1 << i
	}
	generate(1, 0, 0)
}

// Deliberately independent of generator order. Try every relabelling
// preserving colour, even when degrees or activation layers differ.
func orbit(g *graph, n, r int) uint64 {
	best := ^uint64(0)
	var p [bound]int
	var visit func(int, uint32, uint64)
	visit = func(i int, left uint32, v uint64) {
		if i == n {
			best = min(best, v)
			return
		}
		for a := left; a != 0; {
			j := pop(&a)
			if (i < r) != (j < r) {
				continue
			}
			x := v
			for l := 0; l < i; l++ {
				x = (x << 1) | uint64(g[j]>>p[l]&1)
			}
			p[i] = j
			visit(i+1, left&^(1<<j), x)
		}
	}
	visit(0, prefix(n), 0)
	return best
}

func admitted(g *graph, n, r int) bool {
	left := prefix(n)
	for k := uint32(1); k != 0; {
		v := pop(&k)
		left &^= 1 << v
		k |= g[v] & left
	}
	if left != 0 {
		return false
	}
	for i := r; i < n; i++ {
		for j := 0; j < n; j++ {
			common := g[i] & g[j]
			if i == j {
				continue
			}
			if g[i]&(1<<j) != 0 && common != 0 || bits.OnesCount32(common) > 1 {
				return false
			}
		}
	}
	active := prefix(r)
	for i := r; i < n; i++ {
		for j := r; j < n; j++ {
			if bits.OnesCount32(g[j]&active) >= 2 {
				active |= 1 << j
			}
		}
	}
	return active == prefix(n)
}

func TestActivationCensus(t *testing.T) {
	cases, unique := 0, 0
	for n := 2; n <= 7; n++ {
		for r := 2; r <= n; r++ {
			if n == 7 && (r < 3 || r > 5) {
				continue
			}
			byEdges := make([]map[uint64]bool, n+4)
			for i := range byEdges {
				byEdges[i] = map[uint64]bool{}
			}
			allGraphs(n, func(g *graph, edges int) {
				if !admitted(g, n, r) {
					return
				}
				cases++
				byEdges[edges][orbit(g, n, r)] = true
			})
			for budget := n - 1; budget <= n+3; budget++ {
				want := byEdges[budget]
				e := enumerator{red: r, minBlue: n - r, maxBlue: n - r, visit: func(g *graph, m int) {
					signature := orbit(g, n, r)
					if m != n || !want[signature] {
						t.Fatal("unknown or duplicate core", n, r, budget, signature, g[:n])
					}
					delete(want, signature)
					unique++
				}}
				for k := 0; k <= min(budget-2*(n-r), r*(r-1)/2); k++ {
					redGraphs(r, k, func(g *graph, p []perm) { e.start(g, budget-k-(n-r), p) })
				}
				if len(want) != 0 {
					t.Fatal("missing cores", n, r, budget, len(want))
				}
			}
		}
	}
	t.Log("admitted labelled, unique", cases, unique)
}

func smallBFS(g graph, n, r int, x caps) int {
	v := n
	for i := range n {
		for k := 0; k < x.sum(1<<i); k++ {
			g[i] |= 1 << v
			g[v] = 1 << i
			v++
		}
	}
	start := prefix(r)
	d := map[uint32]int{start: 0}
	queue := []uint32{start}
	depth := 0
	for a := 0; a < len(queue); a++ {
		s := queue[a]
		for from := s; from != 0; {
			i := pop(&from)
			for dest := g[i] &^ s; dest != 0; {
				j := pop(&dest)
				next := (s &^ (1 << i)) | (1 << j)
				if _, ok := d[next]; !ok {
					depth = d[s] + 1
					d[next] = depth
					queue = append(queue, next)
				}
			}
		}
	}
	return depth
}

// Check exact separation, then existence over every distribution of
// the leaves. No structural reduction or short-cycle ban in this test.
func TestCapacityAndExact(t *testing.T) {
	cases, queries, yes, no := 0, 0, 0, 0
	for n := 2; n <= 5; n++ {
		allGraphs(n, func(g *graph, edges int) {
			if !g.connected(n) {
				return
			}
			for r := 2; r <= n; r++ {
				if orbit(g, n, r)%11 != 0 && n == 5 {
					continue
				}
				for total := 0; total <= 4; total++ {
					var stats counts
					s := search{g: g, n: n, r: r, quota: total, stats: &stats}
					var rec func(caps, int, int)
					exists := false
					rec = func(x caps, i, left int) {
						if i < n {
							lo := 0
							if i == n-1 {
								lo = left
							}
							for j := lo; j <= left; j++ {
								x.set(i, j)
								rec(x, i+1, left-j)
							}
							return
						}
						goal := smallBFS(*g, n, r, x)
						pass := goal <= 2*r-2
						cases++
						s.tests = s.tests[:0]
						if s.exact(x) == pass {
							t.Fatal("wrong separation", n, r, goal, g[:n], x)
						}
						if !pass {
							no++
						} else {
							yes++
							exists = true
						}
					}
					rec(caps{}, 0, total)
					var test search
					if test.graphPass(g, n, r, total+n-r, false, &stats) != exists {
						t.Fatal("wrong feasibility", n, r, total, g[:n])
					}
					queries++
				}
			}
		})
	}
	if yes == 0 || no == 0 {
		t.Fatal("one-sided corpus")
	}
	t.Log("leaf allocations, feasible, infeasible, queries", cases, yes, no, queries)
}

func TestKnownNeighbours(t *testing.T) {
	// The diameter-three construction K(2,4) with two additional red
	// leaves meets the limit for 17 blues, then fails when one is added.
	var g graph
	for i := 2; i < 8; i++ {
		g[0] |= 1 << i
		g[i] |= 1
		if i < 6 {
			g[1] |= 1 << i
			g[i] |= 2
		}
	}
	for m := 17; m <= 18; m++ {
		var s search
		var stats counts
		ok := s.graphPass(&g, 8, 8, m, false, &stats)
		if ok != (m == 17) {
			t.Fatal(m, ok, stats)
		}
		t.Log(m, ok, stats)
	}
}

// The three disjoint pairs of red neighbors are initially exchangeable.
// The additional 6--7 edge breaks that symmetry. If the next layer used
// the earlier, larger group, it could incorrectly move {0,8} to {0,7},
// which is forbidden because those vertices already have distance two.
func TestWithinLayerBreaksSymmetry(t *testing.T) {
	var target graph
	for _, edge := range [][2]int{{0, 6}, {1, 6}, {2, 7}, {3, 7}, {4, 8}, {5, 8}, {6, 7}, {0, 9}, {8, 9}} {
		u, v := edge[0], edge[1]
		target[u] |= 1 << v
		target[v] |= 1 << u
	}
	if !admitted(&target, 10, 6) {
		t.Fatal("invalid fixture")
	}
	want := orbit(&target, 10, 6)
	for _, lo := range []int{1, 4} {
		hits := 0
		e := enumerator{red: 6, minBlue: lo, maxBlue: 4, visit: func(g *graph, n int) {
			if n == 10 && orbit(g, n, 6) == want {
				hits++
			}
		}}
		redGraphs(6, 0, func(g *graph, a []perm) { e.start(g, 5, a) })
		if hits != 1 {
			t.Fatal(lo, hits)
		}
	}
}

// A star and a path exercise the fourth cap bit and the ninth ball.
func TestNine(t *testing.T) {
	var star, path graph
	for i := 1; i < 9; i++ {
		star[0] |= 1 << i
		star[i] = 1
		path[i-1] |= 1 << i
		path[i] |= 1 << (i - 1)
	}
	var x caps
	x.set(0, 8)
	for i := 1; i < 9; i++ {
		x.set(i, 1)
	}
	if x.sum(prefix(9)) != 16 || x.sum(1) != 8 || path.cone(1, 9).count != 9 {
		t.Fatal(x, path.cone(1, 9))
	}
	var s search
	var stats counts
	if !s.graphPass(&star, 9, 9, 16, true, &stats) || s.result != x ||
		s.graphPass(&star, 9, 9, 17, true, &stats) {
		t.Fatal("bad tree boundary", s.result, stats)
	}
}

// The theta construction has r-4 common neighbours and one extra
// path of length three. Test both sides of the proposed edge budget
// directly on this fixed graph, independent of the enumeration order.
func TestExchanged(t *testing.T) {
	for r := 6; r <= 9; r++ {
		var g graph
		for i := 2; i < r; i++ {
			for j := 0; j <= 1; j++ {
				if i == 2+j {
					continue
				}
				g[j] |= 1 << i
				g[i] |= 1 << j
			}
		}
		g[2] |= 1 << 3
		g[3] |= 1 << 2
		var x caps
		for i := range r {
			x.set(i, bits.OnesCount32(g[i]))
		}
		var stats counts
		s := search{r: r, n: r, g: &g, quota: 4*r - 10, stats: &stats}
		if s.exact(x) || s.graphPass(&g, r, r, 4*r-9, false, &stats) {
			t.Fatal("bad exchange boundary", r, g, x, stats)
		}
		t.Log("exchange", r, x.sum(prefix(r)), stats.Heights)
	}
}

// Recheck the constructive side separately from the non-existence search.
// Root 0 is universal. Root 1 joins t other noncentral roots (FAN section 3).
func TestFanTargets(t *testing.T) {
	for _, spec := range [][3]int{{7, 5, 22}, {8, 3, 17}, {9, 3, 19}} {
		r, extra, m := spec[0], spec[1], spec[2]
		var g graph
		var x caps
		x.set(0, r-1)
		x.set(1, 1+max(0, 2*extra+2-r))
		for i := 1; i < r; i++ {
			g[i] |= 1
			g[0] |= 1 << i
			if i > 1 {
				x.set(i, 1)
				if i <= extra+1 {
					g[1] |= 1 << i
					g[i] |= 2
					x.set(i, 2)
				}
			}
		}
		var stats counts
		s := search{r: r, n: r, g: &g, quota: m, stats: &stats}
		if x.sum(prefix(r)) != m || s.exact(x) {
			t.Fatal("bad fan", spec, g, x)
		}
		t.Log("fan", r, m, r-1+extra+m, stats.Heights)
	}
}
