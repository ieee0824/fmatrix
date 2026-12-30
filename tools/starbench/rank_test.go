package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
	"slices"
	"testing"
)

func TestRankProducts(t *testing.T) {
	defer single.Start()()
	for _, s := range []spec{{"two", 7, 0}, {"two", 9, 0}, {"vary", 11, 0}, {"permuted", 9, 0}, {"trap", 7, 0}, {"noise", 7, 0}} {
		f := s.rankFixture()
		for _, n := range []int{1, 4} {
			for _, method := range rankMethods(f, n) {
				method.Run()
				if method.Name != "blas" && testing.AllocsPerRun(2, method.Run) != 0 {
					t.Fatal(s, n, method.Name)
				}
			}
		}
		for _, m := range rankMethods(f, 0) {
			m.Run()
		}
		if s.group == "two" || s.group == "vary" {
			x, st := rankPlan(f, "cut")
			y, probe := rankPlan(f, "probe")
			if st.lower != 2*f.m*(3*f.b-4) || x.mulCount != st.lower || y.mulCount != x.mulCount || !slices.Equal(st.mask, probe.mask) || x.work(4) != 2 || y.work(1) != 2 {
				t.Fatal(s, x, y, st)
			}
		}
	}
}

func TestRankPerm(t *testing.T) {
	s := spec{"permuted", 9, 0}
	rows, _ := s.rankPerm()
	f := s.rankFixture()
	a := spec{"two", 9, 0}.rankFixture()
	for _, n := range []int{1, 4} {
		q, w := queries(f, n), queries(a, n)
		for i, u := range rows {
			for h := range benchpair.Changes {
				if !slices.Equal(q.want[(h*f.m+i)*n:][:n], w.want[(h*a.m+u)*n:][:n]) {
					t.Fatal(n, h, i, u)
				}
			}
		}
	}
}
