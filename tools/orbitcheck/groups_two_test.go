package main

import (
	"math/bits"
	"testing"

	"fmatrix/orbit"
)

// The graph has up to three vertices on either side. Bit 3*i+j
// represents its edge (i,j). Enumerate dominating sets directly.
func groupDomination(graph int) int {
	best := bits.OnesCount(uint(graph))
	for subset := graph; subset > 0; subset = (subset - 1) & graph {
		cover := 0
		for q := subset; q != 0; q &= q - 1 {
			k := bits.TrailingZeros(uint(q))
			cover |= (7 << (3 * (k / 3))) | (0b001001001 << (k % 3))
		}
		if graph&^cover == 0 {
			best = min(best, bits.OnesCount(uint(subset)))
		}
	}
	return best
}

func TestGroupBoundEdgeDomination(t *testing.T) {
	// Every nonempty spanning subgraph of K_3,3. Verify the optimum
	// by independent subset DP on the rows for the star, by direct
	// edge domination, and check both bounds of the public method.
	for graph := 1; graph < 512; graph++ {
		var a []int64
		for k := 0; k < 9; k++ {
			if graph>>k&1 != 0 {
				a = append(a, int64(k/3+1), int64(4*(k%3+1)))
			}
		}
		m := len(a) / 2
		want := 2 * (m + groupDomination(graph))
		if c := groupStarDP(a); c != want {
			t.Fatalf("graph=%d star=%d domination=%d", graph, c, want)
		}
		for _, noSigns := range []bool{true, false} {
			q, err := orbit.GroupBound(a, m, 2, noSigns)
			if err != nil || q.Lower > want || q.Upper < want || 6*q.Upper > 7*q.Lower {
				t.Fatalf("graph=%d bound=%+v opt=%d err=%v", graph, q, want, err)
			}
			plan, err := orbit.CompileGroups(a, m, 2, q.Labels, q.Groups, orbit.Options{
				Search: orbit.Exact, Objective: orbit.Arithmetic, NoSigns: noSigns,
			})
			if err != nil || plan.Stats().Price != q.Upper {
				t.Fatalf("graph=%d plan does not realize %+v err=%v", graph, q, err)
			}
		}
	}
}

func groupStarDP(a []int64) int {
	m := len(a) / 2
	cost := make([]int, 1<<m)
	dp := make([]int, len(cost))
	for mask := 1; mask < len(cost); mask++ {
		for j := 0; j < 2; j++ {
			// Values used by this test are between 1 and 12.
			// Try every constant including 0.
			best := m
			for c := 0; c <= 12; c++ {
				fee := 0
				if c != 0 {
					fee++
				}
				for i := 0; i < m; i++ {
					if mask>>i&1 != 0 && int(a[2*i+j]) != c {
						fee++
					}
				}
				best = min(best, fee)
			}
			cost[mask] += 2 * best
		}
		dp[mask] = cost[mask]
		for sub := (mask - 1) & mask; sub > 0; sub = (sub - 1) & mask {
			dp[mask] = min(dp[mask], cost[sub]+dp[mask^sub])
		}
	}
	return dp[len(dp)-1]
}

func TestGroupBoundTernaryTwoColumns(t *testing.T) {
	for _, noSigns := range []bool{false, true} {
		trees := groupAllTrees(2, noSigns)
		for mask := 0; mask < 729; mask++ {
			a := make([]int64, 6)
			v := mask
			for i := range a {
				a[i], v = int64(v%3)-1, v/3
			}
			q := groupVerify(t, a, 3, 2, noSigns, trees)
			if 6*q.Upper > 7*q.Lower {
				t.Fatalf("A=%v bounds=%+v", a, q)
			}
		}
	}
}

func TestGroupBoundTightTwo(t *testing.T) {
	// Two copies of K_2,2 and two connecting edges. In type order
	// the matching takes the four diagonal edges. The two connectors
	// alone dominate all edges. B=5 makes both signed differences
	// injective, so a nonstar tree cannot win.
	a := []int64{
		1, 5, 1, 10, 1, 15,
		2, 5, 2, 10, 2, 20,
		3, 15, 3, 20,
		4, 15, 4, 20,
	}
	for _, noSigns := range []bool{false, true} {
		q, err := orbit.GroupBound(a, 10, 2, noSigns)
		if err != nil || q.Lower != 24 || q.Upper != 28 {
			t.Fatalf("expected 24..28, got %+v err=%v", q, err)
		}
		// Each row joins a group centered at (1,15) or (2,20).
		labels := []int{0, 0, 0, 1, 1, 1, 0, 1, 0, 1}
		p, err := orbit.CompileGroups(a, 10, 2, labels, 2, orbit.Options{
			Search: orbit.Exact, Objective: orbit.Arithmetic, NoSigns: noSigns,
		})
		if err != nil || p.Stats().Price != 24 {
			t.Fatalf("two-center plan err=%v", err)
		}
	}
}
