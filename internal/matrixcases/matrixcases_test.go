package matrixcases

import (
	"slices"
	"testing"
)

func TestOrbitRoster(t *testing.T) {
	seen := map[string]bool{}
	specs := Orbit()
	if len(specs) != 34 {
		t.Fatal(len(specs))
	}
	for _, s := range specs {
		if seen[s.Name] || s.Name == "" {
			t.Fatal(s.Name)
		}
		seen[s.Name] = true
		a, e := s.Load()
		if e != nil || a.M != s.M || a.K != s.K || a.Name != s.Name || a.Family != s.Family || len(a.A) != s.M*s.K {
			t.Fatal(s, e)
		}
		if s.M*s.K <= 128*128 {
			b, e := s.Load()
			if e != nil || !slices.Equal(a.A, b.A) || !slices.Equal(a.Labels, b.Labels) {
				t.Fatal("not repeatable", s.Name)
			}
		}
		groups, permuted := Labels(a, false), Labels(a, true)
		if len(groups) != s.M || len(permuted) != s.M || slices.Equal(groups, permuted) {
			t.Fatal("grouping", s.Name)
		}
		slices.Sort(groups)
		slices.Sort(permuted)
		if !slices.Equal(groups, permuted) || groups[0] != 0 || groups[len(groups)-1] != 3 {
			t.Fatal("marginals", s.Name)
		}
	}
}

func TestWalkNoNoise(t *testing.T) {
	for _, g := range []int{1, 4} {
		a := Walk(19, 17, g, 0, true)
		for j := range a.K {
			matches := 0
			for _, sign := range []int64{1, -1} {
				known := make([]bool, g)
				value := make([]int64, g)
				ok := true
				for i := range a.M {
					l := 0
					if g > 1 {
						l = a.Labels[i]
					}
					x := a.A[i*a.K+j] - sign*a.A[i*a.K]
					if known[l] && x != value[l] {
						ok = false
					}
					known[l] = true
					value[l] = x
				}
				if ok {
					matches++
				}
			}
			if matches == 0 {
				t.Fatal(g, j)
			}
		}
	}
}

func TestIntProduct(t *testing.T) {
	a := []int64{1, 2, 3, 4, 5, 6}
	x := []int64{-1 << 63, 7, 4, 5, 6, 7}
	want := []int64{-1<<63 + 26, 38, 56, 95}
	if y := Product(a, x, 2, 3, 2); !slices.Equal(y, want) {
		t.Fatal(y)
	}
	for _, sparse := range []bool{false, true} {
		x := Inputs(128, 4, 73, sparse)
		if len(x) != 512 || !slices.Equal(x, Inputs(128, 4, 73, sparse)) || slices.Equal(x, Inputs(128, 4, 74, sparse)) {
			t.Fatal("inputs")
		}
		for _, a := range x {
			if a < -128 || a > 127 || sparse && (a < -1 || a > 1) {
				t.Fatal(a)
			}
		}
	}
}
