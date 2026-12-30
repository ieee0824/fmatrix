package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func joinTestOptimal(p []joinPiece) int {
	n := len(p)
	if n == 0 {
		return 0
	}
	z := make([]int, n*n)
	for i := n - 1; i >= 0; i-- {
		z[i*n+i] = p[i].weight
		for j := i + 1; j < n; j++ {
			best := maxBandInt
			for k := i; k < j; k++ {
				best = min(best, 1+max(z[i*n+k], z[(k+1)*n+j]))
			}
			z[i*n+j] = best
		}
	}
	return z[n-1]
}

func TestMergeJoinMinimax(t *testing.T) {
	check := func(a []int) {
		p := make([]joinPiece, len(a))
		h := make(MergeHierarchy, len(a))
		for i, w := range a {
			p[i] = joinPiece{lo: i, hi: i + 1, weight: w}
		}
		var stack []int
		j := 0
		for _, b := range minimaxJoin(h, p) {
			if b == 0 {
				stack = append(stack, a[j])
				j++
				continue
			}
			n := len(stack)
			if b != 2 || n < 2 {
				t.Fatal(a, stack, b)
			}
			stack = append(stack[:n-2], 1+max(stack[n-2], stack[n-1]))
		}
		if j != len(a) || len(stack) != 1 || stack[0] != joinTestOptimal(p) {
			t.Fatal(a, stack)
		}
	}
	for m := 1; m <= 8; m++ {
		a := make([]int, m)
		for i := 0; i < 1<<(2*m); i++ {
			for j := range a {
				a[j] = i >> (2 * j) & 3
			}
			check(a)
		}
	}
	rng := rand.New(rand.NewPCG(543, 91))
	for i := 0; i < 10000; i++ {
		a := make([]int, 2+i%14)
		for j := range a {
			a[j] = rng.IntN(10000000)
		}
		check(a)
	}
}

func TestMergeJoinAllTrees(t *testing.T) {
	const bound = 8
	changed, smaller, miss := 0, 0, 0
	for d := 1; d <= bound; d++ {
		degreeCoverTestTrees(d, func(h MergeHierarchy) {
			orig := slices.Clone(h)
			w, _ := degreeCoverTestOracle(t, d, h)
			before, parts, err := h.joinInfo(w, true)
			if err != nil {
				t.Fatal(err)
			}
			best := before.height
			if joinFits(parts, w) {
				best = joinTestOptimal(parts)
			} else {
				miss++
			}
			for mode := MergeJoinMinimax; mode <= MergeJoinEnds; mode++ {
				out, z, err := RejoinMergeHierarchy(d, h, mode)
				if err != nil {
					t.Fatal(err)
				}
				now, b := degreeCoverTestOracle(t, d, out)
				if !slices.Equal(h, orig) || w != z.BeforeCover || z.Cover != now || now > w || b != z.Width ||
					z.BeforeSplits != budgetSmallTestSplits(h) || z.Splits != budgetSmallTestSplits(out) ||
					mode <= MergeJoinLeft && z.Splits > z.BeforeSplits || mode == MergeJoinMinimax && z.Height != best {
					t.Fatal(h, w, mode, out, z, best)
				}
				if !slices.Equal(h, out) {
					changed++
				}
				if now < w {
					smaller++
				}
			}
		})
	}
	if min(changed, smaller, miss) == 0 {
		t.Fatal(changed, smaller, miss)
	}
}

func TestMergeJoinEndpointExample(t *testing.T) {
	x, e := DesignMergeDegreeCover(126, 2)
	if e != nil {
		t.Fatal(e)
	}
	for mode, v := range [][2]int{{9, 125}, {9, 125}, {11, 125}, {8, 155}, {8, 132}} {
		h, z, e := RejoinMergeHierarchy(126, x.Hierarchy, MergeJoin(mode))
		if e != nil || z.Cover != 6 || z.Pieces != 6 || z.Height != v[0] || z.Splits != uint64(v[1]) {
			t.Fatal(mode, z, e)
		}
		clear(h)
		if x.Hierarchy[len(x.Hierarchy)-1] != 2 {
			t.Fatal("aliased hierarchy")
		}
	}
	for _, q := range []struct {
		d    int
		h    MergeHierarchy
		mode MergeJoin
	}{
		{-1, nil, 0}, {2, MergeHierarchy{0, 0}, 0}, {2, MergeHierarchy{0, 0, 2}, 99},
	} {
		if _, _, err := RejoinMergeHierarchy(q.d, q.h, q.mode); err != ErrShape {
			t.Fatal(q, err)
		}
	}
	if h, z, e := RejoinMergeHierarchy(0, nil, 0); e != nil || len(h) != 0 || z.Pieces != 0 || z.Cover != 1 {
		t.Fatal(h, z, e)
	}
}

func TestMergeJoinMillion(t *testing.T) {
	if testing.Short() {
		t.Skip("one million leaves")
	}
	z, e := OptimizeMergeSplits(1000000, 16384, 10, 0)
	if e != nil || !z.Exact() {
		t.Fatal(e)
	}
	for mode, want := range [][2]int{{14, 0}, {14, 0}, {19, 0}, {12, 156}, {12, 77}} {
		_, a, e := RejoinMergeHierarchy(1000000, z.Hierarchy, MergeJoin(mode))
		if e != nil || a.Pieces != 10 || a.Cover != 10 || a.Height != want[0] || a.Splits != z.Splits+uint64(want[1]) {
			t.Fatal(mode, a, e)
		}
	}
}
