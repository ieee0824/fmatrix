package main

import (
	"slices"
	"testing"
)

func TestJoinedControls(t *testing.T) {
	for _, s := range joinedCases() {
		f := s.make()
		g := extract(f)
		want := s.base.b
		if s.variant != "full" {
			want = map[int]int{8: 2, 16: 5}[s.base.b]
		}
		chain, cost, r := chainPlan(g)
		if want != r {
			t.Fatal(s.name(), r, want)
		}
		methods := []plan{chain, bridgePlan(g, false)}
		if want < s.base.b {
			thin := bridgePlan(g, true)
			if chain.mulCount+chain.addCount > thin.mulCount+thin.addCount {
				t.Fatal("an admissible cut was cheaper", s.name(), cost, thin)
			}
			methods = append(methods, thin)
		}
		t.Log(s.name(), "rank", r, "last", slices.Max(cost.Boundary), "first", slices.Min(cost.Boundary), "cost", cost.Cost)
		for _, n := range []int{1, 4} {
			q := queries(f, n)
			for _, p := range methods {
				q.method("joined", p)
			}
		}
	}
}
