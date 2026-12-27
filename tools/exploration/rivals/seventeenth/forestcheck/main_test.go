package main

import (
	"math/bits"
	"os"
	"testing"
)

// Enumerate labelled trees without using their rooted decomposition to
// construct them. Vertex n-1 can serve as the virtual parent of a forest.
func prufer(n, code int) []uint32 {
	g := make([]uint32, n)
	deg := make([]int, n)
	for i := range deg {
		deg[i] = 1
	}
	for i, v := 2, code; i < n; i++ {
		deg[v%n]++
		v /= n
	}
	leaf := func() int {
		for i, x := range deg {
			if x == 1 {
				return i
			}
		}
		panic("no leaf")
	}
	connect := func(u, v int) {
		g[u] |= 1 << v
		g[v] |= 1 << u
		deg[u]--
		deg[v]--
	}
	for i := 2; i < n; i++ {
		connect(leaf(), code%n)
		code /= n
	}
	if n > 1 {
		u := leaf()
		deg[u] = 0
		v := leaf()
		deg[u] = 1
		connect(u, v)
	}
	return g
}
func numTrees(n int) int {
	p := 1
	for i := 2; i < n; i++ {
		p *= n
	}
	return p
}

// Literal, unpruned check of every choice of initial and final subsets.
// The mask on each edge is the component away from the virtual parent.
func TestAllCuts(t *testing.T) {
	hi := 5
	if os.Getenv("FMATRIX_FORESTS") == "full" {
		hi = 6
	}
	st := stats{}
	total, sets, choices := 0, 0, 0
	for n := 1; n <= hi; n++ {
		for i := 0; i < numTrees(n+1); i++ {
			total++
			g := prufer(n+1, i)
			masks := make([]uint32, n)
			var visit func(int, int) uint32
			visit = func(u, p int) uint32 {
				s := uint32(1) << u
				for l := g[u]; l != 0; l &= l - 1 {
					v := bits.TrailingZeros32(l)
					if v != p {
						s |= visit(v, u)
					}
				}
				if u != n {
					masks[u] = s
				}
				return s
			}
			if visit(n, n) != 1<<(n+1)-1 {
				t.Fatal("components")
			}
			for x := uint32(0); x < 1<<n; x++ {
				sets++
				v := make(profile, n+1)
				for y := uint32(0); y < 1<<n; y++ {
					choices++
					cost := 0
					for _, m := range masks {
						cost += abs(bits.OnesCount32(x&m) - bits.OnesCount32(y&m))
					}
					k := bits.OnesCount32(y)
					v[k] = max(v[k], cost)
				}
				a := bits.OnesCount32(x)
				if bits.OnesCount32(g[n]) == 1 && v[a] < sharp(a, n-a) {
					t.Fatal("cut lower bound", g, x, v)
				}
				verify(v, a, &st)
			}
		}
	}
	t.Log("forests", total, "colourings", sets, "source/target pairs", choices, "inequalities", st.frontChecks, "negative", st.negative, "minus two", st.tight)
}

func TestAllMoves(t *testing.T) {
	hi := 6
	if os.Getenv("FMATRIX_FORESTS") == "full" {
		hi = 7
	}
	trees, states, targets := 0, 0, 0
	for n := 1; n <= hi; n++ {
		lower := make(profile, n+1)
		for i := range lower {
			lower[i] = 1 << 30
		}
		dist := make([]byte, 1<<n)
		queue := make([]uint32, 0, choose(n, n/2))
		for i := 0; i < numTrees(n); i++ {
			trees++
			g := prufer(n, i)
			for x := uint32(0); x < 1<<n; x++ {
				states++
				d, seen := bfs(g, x, dist, queue, true)
				targets += seen
				a := bits.OnesCount32(x)
				if seen != choose(n, a) || d < sharp(a, n-a) {
					t.Fatal("moves", g, x, d, seen)
				}
				lower[a] = min(lower[a], d)
			}
		}
		for a, d := range lower {
			if d != sharp(a, n-a) {
				t.Fatal("minimum over all labelled trees", n, a, d)
			}
		}
	}
	t.Log("trees", trees, "colourings", states, "ordered pairs", targets)
}

func TestArms(t *testing.T) {
	for n := 2; n <= 13; n++ {
		for a := 1; 2*a <= n; a++ {
			d, seen := bfs(arms(a, n-a), (1<<a)-1, make([]byte, 1<<n), nil, true)
			if d != sharp(a, n-a) || seen != choose(n, a) {
				t.Fatal("attaining tree", n, a, d, seen)
			}
		}
	}
}
