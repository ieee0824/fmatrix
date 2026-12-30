package factorgrid

import (
	"math/big"
	"slices"
	"testing"
)

// Enumerate all valid postfix encodings without assuming any shape or
// consulting the capacity formula. A visit receives a transient slice.
func degreeCoverTestTrees(d int, visit func(MergeHierarchy)) {
	var h MergeHierarchy
	var walk func(int, int)
	walk = func(remaining, pending int) {
		if remaining == 0 && pending == 1 {
			visit(h)
			return
		}
		if remaining > 0 {
			h = append(h, 0)
			walk(remaining-1, pending+1)
			h = h[:len(h)-1]
		}
		for b := 2; b <= pending; b++ {
			h = append(h, b)
			walk(remaining, pending-b+1)
			h = h[:len(h)-1]
		}
	}
	walk(d, 0)
}

// Read the hierarchy backwards, then directly count distinct parents of
// maximal contained subtrees, independently of prefix/suffix recurrences.
func degreeCoverTestOracle(t *testing.T, d int, h MergeHierarchy) (int, int) {
	t.Helper()
	at, pos, peak := len(h), d, 0
	var groups [][]int
	var read func()
	read = func() {
		if at == 0 {
			t.Fatalf("missing subtree in %v", h)
		}
		at--
		b := h[at]
		if b == 0 {
			pos--
			return
		}
		if b < 2 || b > d {
			t.Fatalf("degree %d in %v", b, h)
		}
		peak = max(peak, b)
		g := make([]int, b+1)
		g[b] = pos
		for i := b - 1; i >= 0; i-- {
			read()
			g[i] = pos
		}
		groups = append(groups, g)
	}
	if d != 0 {
		read()
	}
	if pos != 0 || at != 0 {
		t.Fatalf("d=%d unread=%d unassigned=%d in %v", d, at, pos, h)
	}

	worst := 1
	for l := 0; l < d; l++ {
		for r := l + 1; r <= d; r++ {
			parts := 0
			for _, g := range groups {
				if l <= g[0] && g[len(g)-1] <= r {
					continue
				}
				for i := 1; i < len(g); i++ {
					if l <= g[i-1] && g[i] <= r {
						parts++
						break
					}
				}
			}
			worst = max(worst, parts)
		}
	}
	return worst, peak
}

func TestMergeDegreeCoverAllTrees(t *testing.T) {
	counts := []int{0, 1, 1, 3, 11, 45, 197, 903, 4279}
	for d := 1; d < len(counts); d++ {
		best := make([]int, d+1)
		for i := range best {
			best[i] = d + 1
		}
		count := 0
		degreeCoverTestTrees(d, func(h MergeHierarchy) {
			count++
			want, peak := degreeCoverTestOracle(t, d, h)
			before := slices.Clone(h)
			got, err := MergeHierarchyTransposeRatio(d, h)
			if err != nil || got != want || !slices.Equal(before, h) {
				t.Fatalf("d=%d tree=%v got=%d want=%d err=%v", d, h, got, want, err)
			}
			for b := max(2, peak); b <= d; b++ {
				best[b] = min(best[b], want)
			}
		})
		if count != counts[d] {
			t.Fatalf("d=%d trees=%d", d, count)
		}
		for b := 2; b <= d; b++ {
			z, err := DesignMergeDegreeCover(d, b)
			if err != nil {
				t.Fatal(err)
			}
			got, peak := degreeCoverTestOracle(t, d, z.Hierarchy)
			wantPeak := 2
			for best[wantPeak] != best[b] {
				wantPeak++
			}
			if got != best[b] || z.Cover != got || peak != wantPeak {
				t.Fatalf("d=%d bound=%d result=%+v want=%d peak=%d wantPeak=%d", d, b, z, best[b], peak, wantPeak)
			}
		}
	}
}

// Maximize over all child counts and all combinations of child budgets.
// No diagonal sums, saturation or Delannoy numbers enter this oracle.
func degreeCoverTestCapacity(w, b int) int {
	f := make([][]int, w+1)
	for p := 0; p <= w; p++ {
		f[p] = make([]int, w+1)
		f[p][0], f[0][p] = 1, 1
	}
	for p := 1; p <= w; p++ {
		for s := 1; s <= w; s++ {
			for m := 2; m <= b; m++ {
				suffix := make([]int, m)
				var choose func(int, int)
				choose = func(i, leaves int) {
					if i == m {
						f[p][s] = max(f[p][s], leaves)
						return
					}
					up, us := p, s
					if i > 0 {
						up--
					}
					if i+1 < m {
						us--
					}
				nextPrefix:
					for x := 0; x <= up; x++ {
						for j := 0; j < i; j++ {
							fee := suffix[j] + x
							if j+1 < i {
								fee++
							}
							if fee > w {
								continue nextPrefix
							}
						}
						for y := 0; y <= us; y++ {
							suffix[i] = y
							choose(i+1, leaves+f[x][y])
						}
					}
				}
				choose(0, 0)
			}
		}
	}
	return f[w][w]
}

func TestMergeDegreeCoverCapacity(t *testing.T) {
	for b := 2; b <= 5; b++ {
		for w := 1; w <= 4; w++ {
			n := degreeCoverTestCapacity(w, b)
			for _, d := range []int{n - 1, n, n + 1} {
				want := w
				if d > n {
					want++
				}
				z, err := DesignMergeDegreeCover(d, b)
				if err != nil || z.Cover != want {
					t.Fatalf("bound=%d w=%d capacity=%d d=%d got=%+v err=%v", b, w, n, d, z, err)
				}
				got, err := MergeHierarchyTransposeRatio(d, z.Hierarchy)
				if err != nil || got != want || slices.Max(z.Hierarchy) > b {
					t.Fatalf("bound=%d d=%d got=%d want=%d err=%v", b, d, got, want, err)
				}
			}
		}
	}
}

func TestMergeDegreeCoverRemainders(t *testing.T) {
	for d := 2; d <= 256; d++ {
		for _, b := range []int{2, 3, 4, 5, 6, 7, 16, 31, d, maxBandInt} {
			z, err := DesignMergeDegreeCover(d, b)
			if err != nil {
				t.Fatal(err)
			}
			got, err := MergeHierarchyTransposeRatio(d, z.Hierarchy)
			peak := slices.Max(z.Hierarchy)
			if err != nil || got != z.Cover || peak > b || len(z.Hierarchy) > 2*d-1 {
				t.Fatalf("d=%d b=%d ratio=%d result=%+v err=%v", d, b, got, z, err)
			}
			if peak > 2 {
				prev, err := MergeDegreeCoverRatio(d, peak-1)
				if err != nil || prev <= got {
					t.Fatalf("d=%d peak=%d previous=%d got=%d err=%v", d, peak, prev, got, err)
				}
			}
		}
	}
}

func TestMergeDegreeCoverShape(t *testing.T) {
	for _, d := range []int{0, 1} {
		z, err := DesignMergeDegreeCover(d, maxBandInt)
		if err != nil || z.Cover != 1 || len(z.Hierarchy) != d || d == 1 && z.Hierarchy[0] != 0 {
			t.Fatalf("d=%d result=%+v err=%v", d, z, err)
		}
		if got, err := MergeHierarchyTransposeRatio(d, z.Hierarchy); err != nil || got != 1 {
			t.Fatal(d, got, err)
		}
	}
	for _, v := range [][2]int{{-1, 2}, {0, 0}, {1, 1}, {5, -1}, {linearMax + 1, 2}} {
		if _, err := DesignMergeDegreeCover(v[0], v[1]); err != ErrShape {
			t.Fatal(v, err)
		}
		if v[0] <= linearMax {
			if _, err := MergeDegreeCoverRatio(v[0], v[1]); err != ErrShape {
				t.Fatal(v, err)
			}
		}
	}
	for _, v := range []struct {
		d int
		h MergeHierarchy
	}{
		{-1, nil}, {linearMax + 1, nil}, {0, MergeHierarchy{0}}, {1, nil},
		{1, MergeHierarchy{1}}, {2, MergeHierarchy{0, 0}},
		{2, MergeHierarchy{0, 1, 0}}, {2, MergeHierarchy{0, 2, 0}},
		{2, MergeHierarchy{0, 0, 0}}, {2, MergeHierarchy{0, 0, maxBandInt}},
		{2, MergeHierarchy{0, 0, -maxBandInt - 1}}, {3, MergeHierarchy{0, 0, 2}},
		{3, MergeHierarchy{0, 0, 2, 0, 1}}, {2, MergeHierarchy{0, 0, 2, 1}},
	} {
		if _, err := MergeHierarchyTransposeRatio(v.d, v.h); err != ErrShape {
			t.Fatalf("invalid hierarchy %+v returned %v", v, err)
		}
	}

	// Degenerate left and right combs exercise opposite stack extremes.
	const d = 4096
	left, right := MergeHierarchy{0}, make(MergeHierarchy, d)
	for i := 1; i < d; i++ {
		left = append(left, 0, 2)
		right = append(right, 2)
	}
	for _, h := range []MergeHierarchy{left, right} {
		if got, err := MergeHierarchyTransposeRatio(d, h); err != nil || got != d-1 {
			t.Fatal("comb", got, err)
		}
	}
}

func TestMergeDegreeCoverIntegerLimits(t *testing.T) {
	values := []int{0, 1, 2, 3, 6, 7, 14, 15, linearMax, maxBandInt / 2, maxBandInt - 1, maxBandInt}
	for _, d := range values {
		for _, b := range []int{2, 3, 4, 7, 65537, linearMax, maxBandInt / 2, maxBandInt - 1, maxBandInt} {
			x, y := big.NewInt(1), big.NewInt(2)
			z := big.NewInt(int64(b - 2))
			target := new(big.Int).Add(big.NewInt(int64(d)), big.NewInt(2))
			want := 1
			for {
				next := new(big.Int).Mul(z, x)
				next.Add(next, y)
				next.Add(next, y)
				if next.Cmp(target) >= 0 {
					break
				}
				x, y = y, next
				want++
			}
			if got, err := MergeDegreeCoverRatio(d, b); err != nil || got != want {
				t.Fatalf("d=%d bound=%d got=%d want=%d err=%v", d, b, got, want, err)
			}
		}
	}
}

// Each comparison tree must admit one refinement minimizing every
// interval in the tree at once. Exhaust actual ordered binary trees.
func TestMergeDegreeCoverSimultaneous(t *testing.T) {
	total := 0
	for d := 2; d <= 6; d++ {
		all := transposeBoundEnumerate(0, d)
		degreeCoverTestTrees(d, func(h MergeHierarchy) {
			var fixed [][2]int
			var start []int
			leaf := 0
			for _, b := range h {
				if b == 0 {
					start = append(start, leaf)
					leaf++
					continue
				}
				i := len(start) - b
				fixed = append(fixed, [2]int{start[i], leaf})
				start = start[:i+1]
			}
			var candidates [][][2]int
		nextTree:
			for _, tree := range all {
				for _, v := range fixed {
					if !slices.Contains(tree, v) {
						continue nextTree
					}
				}
				candidates = append(candidates, tree)
			}
			var best [7][7]int
			worst := 0
			for l := 0; l < d; l++ {
				for r := l + 1; r <= d; r++ {
					k := d + 1
					for _, tree := range candidates {
						k = min(k, coverPieces(tree, [2]int{l, r}))
					}
					best[l][r] = k
					worst = max(worst, k)
				}
			}
			if got, err := MergeHierarchyTransposeRatio(d, h); err != nil || got != worst {
				t.Fatal(d, h, got, worst, err)
			}
			for _, source := range all {
				found := false
			nextCandidate:
				for _, tree := range candidates {
					for _, v := range source {
						if coverPieces(tree, v) != best[v[0]][v[1]] {
							continue nextCandidate
						}
					}
					found = true
					break
				}
				if !found {
					t.Fatalf("d=%d hierarchy=%v source=%v", d, h, source)
				}
				total++
			}
		})
	}
	if total != 8966 {
		t.Fatal(total)
	}
}

func TestMergeDegreeCoverUnequalGroups(t *testing.T) {
	z, err := DesignMergeDegreeCover(8, 3)
	if err != nil || z.Cover != 2 {
		t.Fatal(z, err)
	}
	best := 8
	coverSchedules(8, func(widths []int) {
		if slices.Max(widths) > 3 {
			return
		}
		got, err := MergeScheduleTransposeRatio(8, widths)
		if err != nil {
			t.Fatal(err)
		}
		best = min(best, got)
	})
	if best != 3 {
		t.Fatal("uniform schedule minimum", best)
	}
}
