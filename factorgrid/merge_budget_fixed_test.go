package factorgrid

import (
	"slices"
	"testing"
)

func fixedTestWitness(t *testing.T, h MergeHierarchy, d, b, w int, want uint64) {
	t.Helper()
	ratio, err := MergeHierarchyTransposeRatio(d, h)
	if err != nil || ratio > w {
		t.Fatalf("invalid hierarchy d=%d b=%d w=%d: cover=%d err=%v", d, b, w, ratio, err)
	}
	var cost uint64
	for _, arity := range h {
		if arity > b {
			t.Fatalf("arity %d above %d", arity, b)
		}
		m := uint64(arity)
		cost += (m*m*m - m) / 6
	}
	if cost != want {
		t.Fatalf("d=%d b=%d w=%d cost=%d want=%d", d, b, w, cost, want)
	}
}

// Independently enumerate all ordered trees in postorder. Compute each
// interval cover from the children fully inside it, grouped by parent.
func fixedTestAllTrees(d int) [][]uint64 {
	type interval struct{ l, r, owner int }
	nodes := make([]interval, 0, 2*d)
	best := make([][]uint64, d+1)
	for i := range best {
		best[i] = make([]uint64, d+1)
		for j := range best[i] {
			best[i][j] = ^uint64(0)
		}
	}
	var visit func(int, []int, int, uint64)
	visit = func(next int, stack []int, peak int, fee uint64) {
		if next == d && len(stack) == 1 {
			worst := 1
			for lo := 0; lo < d; lo++ {
				for hi := lo + 1; hi <= d; hi++ {
					mask := uint64(0)
					count := 0
					for _, v := range nodes {
						if v.owner < 0 || v.l < lo || v.r > hi {
							continue
						}
						p := nodes[v.owner]
						bit := uint64(1) << v.owner
						if (p.l < lo || p.r > hi) && mask&bit == 0 {
							mask |= bit
							count++
						}
					}
					worst = max(worst, count)
				}
			}
			for b := peak; b <= d; b++ {
				for w := worst; w <= d; w++ {
					best[b][w] = min(best[b][w], fee)
				}
			}
			return
		}
		k := len(nodes)
		if next < d {
			nodes = append(nodes, interval{next, next + 1, -1})
			visit(next+1, append(slices.Clone(stack), k), peak, fee)
			nodes = nodes[:k]
		}
		for m := 2; m <= len(stack); m++ {
			cut := len(stack) - m
			nodes = append(nodes, interval{nodes[stack[cut]].l, next, -1})
			for _, child := range stack[cut:] {
				nodes[child].owner = k
			}
			visit(next, append(slices.Clone(stack[:cut]), k), max(peak, m), fee+uint64((m*m*m-m)/6))
			for _, child := range stack[cut:] {
				nodes[child].owner = -1
			}
			nodes = nodes[:k]
		}
	}
	visit(0, nil, 0, 0)
	return best
}

func TestMergeFixedAllOrderedTrees(t *testing.T) {
	for d := 2; d <= 8; d++ {
		best := fixedTestAllTrees(d)
		for b := 2; b <= d; b++ {
			for w := 1; w <= d; w++ {
				want := best[b][w]
				z, err := OptimizeFixedMergeSplits(d, b, w, 0)
				if want == ^uint64(0) {
					if err != ErrMergeLimit || z.Exact() {
						t.Fatalf("infeasible d=%d b=%d w=%d result=%+v err=%v", d, b, w, z, err)
					}
					continue
				}
				if err != nil || !z.Exact() || z.Splits != want {
					t.Fatalf("d=%d b=%d w=%d result=%+v want=%d err=%v", d, b, w, z, want, err)
				}
				fixedTestWitness(t, z.Hierarchy, d, b, w, want)
				// Exercise the priced DP even where the public entry
				// point uses the simpler small-width construction.
				if w < degreeCoverRatio(d, 2) {
					p := bracketBudget(w, d, b)
					h, paid, ok := fixedBudgetSearch(&p, fixedDefaultChecks)
					if !ok || paid+uint64(d-1) != want {
						t.Fatal(d, b, w, ok, paid, want)
					}
					fixedTestWitness(t, h, d, b, w, want)
				}
			}
		}
	}
}

// For each exact leaf target up to d, compute the least extra cost of
// reaching or exceeding it. No price, marginal fee, loss or cap is used.
// Child demands are split directly; the parent's arity is tried as a unit.
func fixedTestTargets(w, b, d int) []int {
	const inf = 1 << 28
	combine := func(x, y []int) []int {
		z := make([]int, d+1)
		for n := range z {
			z[n] = inf
			for k := 0; k <= n; k++ {
				z[n] = min(z[n], x[k]+y[n-k])
			}
		}
		return z
	}
	side := w + 1
	tables := make([][]int, side*side)
	root := make([]int, d+1)
	for n := 1; n <= d; n++ {
		root[n] = inf
	}
	for a := 0; a < side; a++ {
		for b0 := 0; b0 < side && a+b0 <= side; b0++ {
			i := a*side + b0
			if a == 0 || b0 == 0 {
				tables[i] = make([]int, d+1)
				for n := 2; n <= d; n++ {
					tables[i][n] = inf
				}
				continue
			}
			parts := combine(tables[i-1], tables[i-side])
			best := slices.Clone(parts)
			for m := 3; m <= b; m++ {
				parts = combine(parts, tables[i-side-1])
				bill := (m*m*m-m)/6 - (m - 1)
				for n, cost := range parts {
					best[n] = min(best[n], cost+bill)
				}
			}
			tables[i] = best
			if a+b0 == side {
				root = combine(root, best)
			}
		}
	}
	return root
}

func TestMergeFixedTargets(t *testing.T) {
	for _, row := range [][3]int{{5, 4, 326}, {6, 4, 220}, {5, 5, 300}, {5, 6, 310}} {
		w, b, limit := row[0], row[1], row[2]
		expense := fixedTestTargets(w, b, limit)
		for d := 1<<(w+1) - 1; d <= limit; d++ {
			z, err := OptimizeFixedMergeSplits(d, b, w, 0)
			want := uint64(expense[d] + d - 1)
			if err != nil || !z.Exact() || z.Splits != want || z.PriceLower > want {
				t.Fatalf("d=%d b=%d w=%d result=%+v want=%d err=%v", d, b, w, z, want, err)
			}
			fixedTestWitness(t, z.Hierarchy, d, b, w, want)
		}
	}
}

func TestMergeFixedIntegerGaps(t *testing.T) {
	for _, row := range []struct {
		d, b, w                  int
		price, optimal, num, den uint64
	}{
		{174, 4, 6, 15, 16, 1, 2},
		{778, 4, 8, 28, 30, 1, 7},
		{112, 4, 5, 39, 39, 5, 4},
		{278, 5, 5, 379, 380, 13, 5},
		{846, 5, 6, 1202, 1203, 13, 5},
		{308, 6, 5, 451, 453, 20, 7},
	} {
		u := row
		z, err := OptimizeFixedMergeSplits(u.d, u.b, u.w, 0)
		base := uint64(u.d - 1)
		if err != nil || z.Num != u.num || z.Den != u.den || z.Splits != base+u.optimal ||
			z.PriceLower != base+u.price || !z.Exact() {
			t.Fatalf("input=%+v got=%+v err=%v", u, z, err)
		}
		fixedTestWitness(t, z.Hierarchy, u.d, u.b, u.w, base+u.optimal)
		again, e := OptimizeFixedMergeSplits(u.d, u.b, u.w, ^uint64(0))
		if e != nil || !slices.Equal(z.Hierarchy, again.Hierarchy) {
			t.Fatalf("non-deterministic witness for %+v", u)
		}
	}
}

func TestMergeFixedLimits(t *testing.T) {
	for _, v := range [][3]int{{-1, 3, 1}, {2, 1, 1}, {2, 3, 0}, {linearMax + 1, 4, 4}} {
		if _, err := OptimizeFixedMergeSplits(v[0], v[1], v[2], 0); err != ErrShape {
			t.Fatal(v, err)
		}
	}
	for _, d := range []int{0, 1, 2} {
		z, err := OptimizeFixedMergeSplits(d, maxBandInt, maxBandInt, 0)
		if err != nil || !z.Exact() || z.Cover != 1 || z.Splits != uint64(max(0, d-1)) {
			t.Fatal(d, z, err)
		}
	}
	for _, limit := range []uint64{1, 174, 174 + 4*49} {
		z, err := OptimizeFixedMergeSplits(174, 4, 6, limit)
		if err != ErrMergeFixedLimit || z.Hierarchy != nil || z.Exact() {
			t.Fatal(limit, err, z)
		}
	}
	if _, err := OptimizeFixedMergeSplits(linearMax, 4, degreeCoverRatio(linearMax, 4), 1); err != ErrMergeFixedLimit {
		t.Fatal(err)
	}
	// Check the price cap without constructing a large hierarchy.
	s := fixedBudget{side: 2, degree: 1 << 14, den: (1 << 28) - 1, state: make([]fixedState, 4)}
	s.bound = s.den * coverMarginal(s.degree-2)
	s.fill(s.bound)
	if s.state[3].score != 2*s.bound {
		t.Fatal(s.state[3].score)
	}
	if _, ok := s.repair(0, 0, 1<<30+1); ok {
		t.Fatal("unrepresentable span accepted")
	}
	s.checks = 1
	v := []fixedChoice{{}}
	if z := s.join(v, v, false, nil, 1, 0); z != nil {
		t.Fatal("no record budget")
	}
}
