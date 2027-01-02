package main

import (
	"math/rand/v2"
	"testing"
)

// Independent quadratic oracle. Try every possible last cut, even inside
// a plateau and even when a later cut is already reachable.
func prefixFewest(a []int8, m, k int, shortcut bool) int {
	cost := make([]int, k+1)
	radius := make([]int, k+1)
	for i := 1; i <= k; i++ {
		radius[i] = prefixChoice(i, shortcut, shortcut).radius()
	}
	var weights [3]int
	for i := 1; i <= k; i++ {
		cost[i] = i
		clear(weights[:])
		for s := i - 1; s >= max(0, i-prefixCap); s-- {
			peak := 0
			for row := range m {
				if a[row*k+s] != 0 {
					weights[row]++
				}
				peak = max(peak, weights[row])
			}
			old := max(1, radius[s])
			if shortcut {
				old = radius[s] + 1
			}
			if old+radius[i]+peak <= twistBase {
				cost[i] = min(cost[i], cost[s]+1)
			}
		}
	}
	return cost[k]
}

func TestPrefixMinimum(t *testing.T) {
	const k = 3755
	a := make([]int8, k)
	for i := range a {
		if i < 1879 || i >= 2090 {
			a[i] = 1
		}
	}
	old := prefixSteps(a, 1, k, false, false, false)
	opt, _ := prefixMinimum(a, 1, k, false, false, false)
	if len(old) != 3 || old[0].end != 2090 || len(opt) != 2 || opt[0].end != 2089 || prefixFewest(a, 1, k, false) != 2 {
		t.Fatalf("counterexample %v %v", old, opt)
	}
	rng := rand.New(rand.NewPCG(8603, 1749))
	for _, n := range []int{1, 2031, 3679, 5051} {
		for _, shortcut := range []bool{false, true} {
			x := make([]int8, 2*n)
			for i := range x {
				x[i] = int8(rng.IntN(3) - 1)
			}
			plan, probes := prefixMinimum(x, 2, n, false, shortcut, shortcut)
			if len(plan) != prefixFewest(x, 2, n, shortcut) || probes > 80+len(plan) {
				t.Fatal(n, shortcut, len(plan), probes)
			}
			verifyPrefixCuts(t, x, 2, n, plan)
		}
	}
}

func verifyPrefixCuts(t *testing.T, x []int8, m, k int, plan []prefixStep) {
	t.Helper()
	end := 0
	prev := prefixRule{}
	for _, v := range plan {
		if v.begin != end || v.end <= end || v.end-end > prefixCap || v.peak != prefixPeak(x, m, k, end, v.end) || v.peak > v.rule.limit(prev) {
			t.Fatal(v)
		}
		end, prev = v.end, v.rule
	}
	if end != k {
		t.Fatal(end, k)
	}
}

func TestPrefixMeasuredMinimum(t *testing.T) {
	if testing.Short() {
		t.Skip("full left inputs")
	}
	for _, c := range prefixCases() {
		rng := rand.New(rand.NewPCG(c.seed, uint64(c.k)))
		a := make([]int8, c.m*c.k)
		for i := range a {
			a[i] = int8(rng.IntN(3) - 1)
		}
		plan, probes := prefixMinimum(a, c.m, c.k, false, false, false)
		verifyPrefixCuts(t, a, c.m, c.k, plan)
		greedy := prefixSteps(a, c.m, c.k, false, false, false)
		if len(plan) > len(greedy) || probes > 80+len(plan) {
			t.Fatal(c.name, len(plan), len(greedy), probes)
		}
		t.Log(c.name, "greedy", len(greedy), "minimum", len(plan), "probes", probes)
	}
}
