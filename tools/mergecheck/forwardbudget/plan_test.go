package main

import (
	"math"
	"testing"
)

func TestSmallDirectGame(t *testing.T) {
	// All ordered binary refinements of the top three or four children.
	// A weighted depth bound holds for every priority permutation. For the
	// converse use a single priority vector and charges on physical cuts.
	a, b, x, y := star(2), star(2), branch(), branch()
	for _, tc := range []struct {
		trees               []*tree
		mix, priority, mass []int
		numerator           int
	}{
		{
			[]*tree{branch(a, branch(x, b)), branch(branch(a, x), b)},
			[]int{1, 1}, []int{4, 1, 2, 3}, []int{1, 0, 0, 1}, 5,
		},
		{
			[]*tree{
				branch(a, branch(x, branch(y, b))),
				branch(a, branch(branch(x, y), b)),
				branch(branch(a, x), branch(y, b)),
				branch(branch(a, branch(x, y)), b),
				branch(branch(branch(a, x), y), b),
			},
			[]int{0, 2, 1, 2, 0}, []int{5, 1, 3, 2, 4}, []int{2, 0, 1, 0, 2}, 13,
		},
	} {
		depth := make([]int, len(tc.mass))
		best := 100
		for treeID, u := range tc.trees {
			paid := 0
			var walk func(*tree, int) int
			walk = func(v *tree, l int) int {
				if len(v.kids) == 0 {
					return l + 1
				}
				end := walk(v.kids[0], l)
				k := end - 1
				r := walk(v.kids[1], end)
				for j := l; j < r-1; j++ {
					depth[j] += tc.mix[treeID]
					seen := true
					for q := minInt(j, k); q <= maxInt(j, k); q++ {
						if tc.priority[q] > tc.priority[j] {
							seen = false
						}
					}
					if seen {
						paid += tc.mass[j]
					}
				}
				return r
			}
			walk(u, 0)
			best = minInt(best, paid)
		}
		totalMix, totalMass, worst := 0, 0, 0
		for _, v := range tc.mix {
			totalMix += v
		}
		for i, v := range tc.mass {
			totalMass += v
			worst = maxInt(worst, depth[i])
		}
		if totalMass != totalMix || worst != tc.numerator || best != tc.numerator {
			t.Fatalf("direct game numerator %d: upper %d/%d lower %d/%d", tc.numerator, worst, totalMix, best, totalMass)
		}
	}
}

func TestGrowthAndWindows(t *testing.T) {
	for _, tc := range []struct {
		d, b    int
		e       int64
		h, p, w int
		cost    int64
	}{
		{7, 3, 6, 2, 2, 3, 6},
		{9, 3, 1, 3, 4, 4, 0},    // only one leaf fits from a two-leaf package
		{18, 3, 1, 4, 5, 6, 0},   // a non-wrapping partial window
		{19, 4, 21, 3, 4, 5, 16}, // wrapping partial window
		{10, 4, 21, 2, 2, 3, 21},
		{2376, 3, 2368, 9, 9, 17, 1388},
		{maxLeaves, maxLeaves, 0, 14, 14, 26, 0},
		{maxLeaves, maxLeaves, extra(maxLeaves), 1, 1, 1, extra(maxLeaves)},
	} {
		c := certify(tc.d, tc.b, tc.e)
		z := inspect(c.witness(tc.d))
		if c.h != tc.h || z.n != tc.d || z.degree > tc.b || z.cost != tc.cost || z.p != tc.p || z.w != tc.w {
			t.Fatalf("%+v: h=%d got %+v", tc, c.h, z)
		}
	}
	for _, u := range []*tree{
		star(7), branch(star(3), star(4), star(2)), branch(star(5), branch(), star(7), star(3)),
	} {
		base := inspect(u)
		for k := 1; k < base.n; k++ {
			z := inspect(window(u, k))
			if z.n != k || z.p > base.p+1 || z.cost*int64(base.n) > base.cost*int64(k-1) {
				t.Fatalf("cyclic window: n=%d k=%d base=%+v got %+v", base.n, k, base, z)
			}
		}
	}
}

func TestSmallThresholds(t *testing.T) {
	for _, tc := range []struct {
		d, b int
		e    int64
		want string
	}{
		{4, 4, 7, "1"},
		{4, 4, 6, "2"},
		{7, 3, 6, "5/2"},
		{7, 3, 5, ">=3"},
		{10, 4, 21, "13/5"},
		{10, 4, 20, ">=3"},
	} {
		got, u := belowThree(tc.d, tc.b, tc.e)
		if got != tc.want {
			t.Fatalf("%+v got %s", tc, got)
		}
		if u != nil {
			z := summarizeTree(u)
			if z.n != tc.d || z.cost > tc.e || z.degree > tc.b || classify(z.ratio()) != tc.want {
				t.Fatalf("%+v got %+v", tc, z)
			}
		}
	}
	if got := notation(endpoints(7, 3)); got != "((...).(...))" {
		t.Fatalf("notation %q", got)
	}
}

func TestCostBoundsAndOptions(t *testing.T) {
	for m := 3; m <= maxLeaves; m++ {
		if extra(m)-extra(m-1) != marginal(m-2) {
			t.Fatalf("marginal at %d", m)
		}
	}
	for _, q := range []input{
		{d: 1, degree: 2}, {d: maxLeaves + 1, degree: 2}, {d: 2, degree: 1},
		{d: 3, degree: 3, budget: -1}, {d: 3, degree: 3, p: 1},
		{d: 3, degree: 3, cover: 1}, {d: 3, degree: 2, p: 129, cover: 1},
		{d: 96, degree: 10, p: 24, cover: 24}, {d: 2, degree: 3, saturation: 1},
		{d: 9, degree: 3, p: 2, cover: 2, saturation: 2},
	} {
		if q.validate() == nil {
			t.Fatalf("accepted %+v", q)
		}
	}
	if err := run(input{d: 7, degree: 3, budget: math.MaxInt64, p: 2, cover: 3}); err != nil {
		t.Fatal(err)
	}
}
