package main

import (
	"math/bits"
	"slices"
	"testing"
)

// All maximal triangle-free graphs of order n from order n-1. Delete
// any vertex v, saturate the remaining graph and note that every added
// edge is inside N(v). Conversely try every such set, adding v back
// after removing its internal edges. See Brinkmann, Goedgebeur and
// Schlage-Puchta, arXiv:1208.0501, p.7, Definition 1 and expansion.
// The small implementation here enumerates all subsets, deduplicating
// *after* each expansion by the full canonical adjacency triangle.
func extendTriangleFree(parents []graph, n int) []graph {
	seen := map[graphID]bool{}
	var next []graph
	all := (1 << n) - 1
	g := make(graph, n)
	for _, p := range parents {
		for set := 1; set < 1<<(n-1); set++ {
			touched := set
			for x := set; x != 0; x &= x - 1 {
				touched |= p[bits.TrailingZeros(uint(x))]
			}
			if touched != all>>1 {
				continue
			}
			copy(g, p)
			g[n-1] = set
			for x := set; x != 0; x &= x - 1 {
				i := bits.TrailingZeros(uint(x))
				g[i] = p[i]&^set | 1<<(n-1)
			}
			// The old graph already witnessed distance <=2 between
			// unselected vertices. Selected pairs share the new vertex.
			valid := true
			for x := set; x != 0; x &= x - 1 {
				i := bits.TrailingZeros(uint(x))
				covered := set | g[i]
				for y := g[i] &^ (1 << (n - 1)); y != 0; y &= y - 1 {
					covered |= g[bits.TrailingZeros(uint(y))]
				}
				if covered != all {
					valid = false
					break
				}
			}
			if !valid {
				continue
			}
			k := canonical(g, 0)
			if !seen[k] {
				seen[k] = true
				next = append(next, slices.Clone(g))
			}
		}
	}
	return next
}

// In diameter <=2, a set S with |S|>=2 has enough leaves in N[S]:
// deg(N[S])>=r-|S|+2. A pair of deficits therefore has to meet S
// at least deg(S)-(|N[S]|+|S|-2) times when |N[S]|+|S|-2<r.
type demand struct{ set, need int }

func pairDemands(g graph) []demand { return boundedDemands(g, len(g)) }

func boundedDemands(g graph, limit int) []demand {
	n := len(g)
	var d []demand
	for set := 1; set < 1<<n; set++ {
		c := bits.OnesCount(uint(set))
		if c < 2 || c > limit || 2*c >= n+2 {
			continue
		}
		near, total := set, 0
		for x := set; x != 0; x &= x - 1 {
			adj := g[bits.TrailingZeros(uint(x))]
			near |= adj
			total += bits.OnesCount(uint(adj))
		}
		cap := c + bits.OnesCount(uint(near)) - 2
		if cap >= n || total <= cap {
			continue
		}
		if total > cap+2 {
			return []demand{{set, 3}}
		}
		d = append(d, demand{set, total - cap})
	}
	return d
}

func meetsPair(d []demand, mask int) bool {
	for _, v := range d {
		if bits.OnesCount(uint(v.set&mask)) < v.need {
			return false
		}
	}
	return true
}

func regularTriangleFree(n int, visit func(graph, int, int)) {
	if n < 3 {
		return
	}
	all := func(g graph) {
		for i := range g {
			for j := range i {
				visit(g, i, j)
			}
		}
	}
	for p := 1; p <= min(n/2, 2); p++ {
		g := make(graph, n)
		g.join(0, p, n)
		all(g)
	}
	if n >= 5 {
		g := make(graph, n)
		// Two terminals, k=n-4 common neighbours and one 3-edge path.
		g.join(0, 2, n-2)
		g.link(0, n-2)
		g.link(n-2, n-1)
		g.link(n-1, 1)
		all(g)
	}
	if n >= 7 {
		// Independent parts X=0, Q=1,2, Y=3, B=4, A=5..n-1
		// on a five-cycle with all consecutive parts joined.
		g := make(graph, n)
		g.join(0, 1, 3)
		g.join(1, 3, 4)
		g.link(3, 4)
		g.join(4, 5, n)
		for i := 5; i < n; i++ {
			g.link(0, i)
		}
		for i := 1; i <= 3; i++ {
			for j := 4; j < n; j++ {
				if n == 7 || j == 4 {
					visit(g, i, j)
				}
			}
		}
	}
}

// The exceptions to the four unbounded families use just three graphs.
// Each entry gives the open-neighbourhood masks and the marked pair.
func sporadicTriangleFree(n int, visit func(graph, int, int)) {
	switch n {
	case 7:
		visit(graph{44, 112, 81, 81, 14, 3, 14}, 4, 2)
	case 8:
		g := graph{44, 112, 193, 81, 138, 131, 14, 52}
		visit(g, 1, 0)
		visit(g, 2, 0)
		visit(g, 3, 0)
		visit(g, 3, 1)
	case 10:
		g := graph{88, 448, 608, 769, 161, 276, 7, 530, 42, 140}
		visit(g, 1, 0)
		visit(g, 3, 0)
	}
}

// Each resulting key represents exactly one isomorphism type with
// unordered marked pair, independent of the generator's representatives.
func TestTriangleFree(t *testing.T) {
	want := []int{0, 1, 1, 1, 2, 3, 4, 6, 10, 16, 31, 61, 147, 392}
	parents := []graph{{0}}
	for n := 2; n < len(want); n++ {
		parents = extendTriangleFree(parents, n)
		if len(parents) != want[n] {
			t.Fatalf("n=%d graphs=%d want %d", n, len(parents), want[n])
		}
		if n < 3 {
			continue
		}
		tried, passing := 0, 0
		var minimum [14]int
		expected := map[graphID]bool{}
		regularTriangleFree(n, func(g graph, x, y int) { expected[canonical(g, 1<<x|1<<y)] = false })
		regular := len(expected)
		sporadicTriangleFree(n, func(g graph, x, y int) {
			key := canonical(g, 1<<x|1<<y)
			if _, exists := expected[key]; exists {
				t.Fatalf("duplicate exception n=%d %v", n, key)
			}
			expected[key] = false
			h := g.prepare()
			s := slices.Clone(h.degree)
			s[x]--
			s[y]--
			if h.radius(s) > 2*n-2 {
				t.Fatal("bad height on exception", g, x, y)
			}
		})
		for _, g := range parents {
			for i, a := range g {
				closed := a | 1<<i
				for x := a; x != 0; x &= x - 1 {
					b := g[bits.TrailingZeros(uint(x))]
					if a&b != 0 {
						t.Fatal("triangle", g)
					}
					closed |= b
				}
				if closed != (1<<n)-1 {
					t.Fatal("not diameter two", g)
				}
			}
			bySize := [14][]demand{}
			for c := 2; c <= n/2; c++ {
				bySize[c] = boundedDemands(g, c)
			}
			d := pairDemands(g)
			var h *model
			if n <= 9 {
				h = g.prepare()
			}
			for i := range n {
				for j := range i {
					tried++
					mark := 1<<i | 1<<j
					pass := meetsPair(d, mark)
					if !pass {
						first := 0
						for c := 2; c <= n/2; c++ {
							if !meetsPair(bySize[c], mark) {
								first = c
								break
							}
						}
						if first == 0 {
							t.Fatal("no small witness", n, g, mark)
						}
						minimum[first]++
						if first >= 5 {
							t.Fatal("large defect", n, first, g, i, j)
						}
					}
					if h != nil {
						s := slices.Clone(h.degree)
						s[i]--
						s[j]--
						if pass != (h.radius(s) <= 2*n-2) {
							t.Fatalf("subset rule %v %d %d", g, i, j)
						}
					}
					if !pass {
						continue
					}
					passing++
					key := canonical(g, mark)
					if _, known := expected[key]; !known {
						t.Fatalf("new exception %v %d %d", g, i, j)
					}
					expected[key] = true
				}
			}
		}
		for key, witness := range expected {
			if !witness {
				t.Errorf("missing n=%d key=%v", n, key[:n])
			}
		}
		t.Log("first defect", n, minimum)
		t.Log("mtf", n, len(parents), tried, passing, regular, len(expected)-regular)
	}
}
