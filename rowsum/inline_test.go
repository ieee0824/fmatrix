package rowsum

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

func validIndependent(t *testing.T, g []links, use []bool, size int) {
	t.Helper()
	n := 0
	for i, x := range use {
		if !x {
			continue
		}
		n++
		for _, j := range g[i].adj[:g[i].n] {
			if use[j] {
				t.Fatal("adjacent", g, use, i, j)
			}
		}
	}
	if n != size {
		t.Fatal(n, size)
	}
}

// All six-vertex graphs with at most two predecessors and two
// successors in the given order. The circuit graphs are a subclass.
func TestDoubleCover(t *testing.T) {
	const n = 6
	var total, complete int
	for edges := 0; edges < 1<<15; edges++ {
		var in, out [n]int
		g := make([]links, n)
		var mask [n]uint
		ok := true
		h := 0
		for i := range n {
			for j := range i {
				bit := h
				h++
				if edges&(1<<bit) == 0 {
					continue
				}
				in[i]++
				out[j]++
				if in[i] > 2 || out[j] > 2 {
					ok = false
					continue
				}
				g[i].add(j)
				g[j].add(i)
				mask[i] |= 1 << j
				mask[j] |= 1 << i
			}
		}
		if !ok {
			continue
		}
		total++
		want := 0
		for m := uint(1); m < 1<<n; m++ {
			valid := true
			for q := m; q != 0; q &= q - 1 {
				if mask[bits.TrailingZeros(q)]&m != 0 {
					valid = false
					break
				}
			}
			if valid {
				want = max(want, bits.OnesCount(m))
			}
		}
		for _, budget := range []int64{0, 6, 12, 18, 24, 1 << 20} {
			left := budget
			picked, got, upper, lp := independentLinks(g, &left)
			validIndependent(t, g, picked, got)
			if left < 0 || got > want || upper < want || upper > n {
				t.Fatal(g, budget, got, want, upper, left)
			}
			if lp {
				complete++
				if 3*(n-got) > 4*(n-want) || 3*got < n {
					t.Fatal("LP rounding", g, got, want)
				}
			}
			if budget == 1<<20 && (!lp || got != want || upper != want) {
				t.Fatal("exact", g, got, upper, want)
			}
		}
	}
	t.Log("graphs", total, "completed LPs", complete)
}

func TestInlineCycles(t *testing.T) {
	// Even cycles are bipartite. Odd cycles may be above the
	// 64-vertex exact search limit but their LP bound rounds down.
	for _, n := range []int{3, 4, 9, 10, 127, 128, 1001, 1002} {
		g := make([]links, n)
		for i := range n {
			j := (i + 1) % n
			g[i].add(j)
			g[j].add(i)
		}
		left := int64(1000000)
		take, m, ub, ok := independentLinks(g, &left)
		validIndependent(t, g, take, m)
		if !ok || m != n/2 || ub != m {
			t.Fatal(n, m, ub, ok)
		}
	}
}

func TestInlineFeasible(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261229, 8801))
	for trial := range 1200 {
		m, k := 2+rng.IntN(31), 3+rng.IntN(20)
		rows := make([]int, m)
		used := 0
		for i := range rows {
			rows[i] = 1 + rng.IntN((1<<k)-1)
			used |= rows[i]
		}
		rows[0] |= ((1 << k) - 1) ^ used
		g := fromMasks(rows, k)
		var s Stats
		c := standard(g, &s, Options{WedgeBudget: 1 << 20})
		before := tally(c)
		adj, key := binaryLinks(c)
		budget := int64(rng.IntN(1000))
		take, x, _, _ := independentLinks(adj, &budget)
		validIndependent(t, adj, take, x)
		out := expandBinary(c, key, take)
		checkCircuit(t, out, k, rows, len(c.sums))
		after := tally(out)
		if before.adds+x != after.adds || before.kept-x != after.kept {
			t.Fatal(trial, before, after, x)
		}
	}
}
