package factorgrid

import (
	"math/big"
	"slices"
	"testing"
)

func budgetTestDesign(t *testing.T, d, b int, s uint64) MergeBudgetDesign {
	t.Helper()
	z, e := DesignMergeBudget(d, b, s)
	if e != nil {
		t.Fatalf("d=%d B=%d S=%d: %v", d, b, s, e)
	}
	c, err := MergeHierarchyTransposeRatio(d, z.Hierarchy)
	peak := 0
	if len(z.Hierarchy) > 0 {
		peak = slices.Max(z.Hierarchy)
	}
	if err != nil || c != z.Cover || peak != z.Degree || peak > b || z.Splits > s ||
		z.Splits != budgetSmallTestSplits(z.Hierarchy) || z.MinimumSplits > s ||
		z.Cover < z.Lower || z.Cover > z.Lower+1 {
		t.Fatalf("bad witness d=%d B=%d S=%d actual=(%d,%d) cover=[%d,%d] splits=%d minimum=%d err=%v", d, b, s, c, peak, z.Lower, z.Cover, z.Splits, z.MinimumSplits, err)
	}
	return z
}

// All ordered shapes at each attainable trial count and the integer
// just below it. Count the worst interval directly on the physical tree.
func TestMergeBudgetArbitraryTrees(t *testing.T) {
	for d := 2; d <= 9; d++ {
		var best [10][10]uint64
		degreeCoverTestTrees(d, func(h MergeHierarchy) {
			w, b := degreeCoverTestOracle(t, d, h)
			s := budgetSmallTestSplits(h)
			for j := b; j <= d; j++ {
				for k := w; k <= d; k++ {
					if best[j][k] == 0 || best[j][k] > s {
						best[j][k] = s
					}
				}
			}
		})
		for b := 2; b <= d; b++ {
			for w := 1; w <= d; w++ {
				s := best[b][w]
				l, ok, err := MergeCoverSplitBound(d, b, w)
				if err != nil || ok != (s != 0) || l > s {
					t.Fatalf("d=%d B=%d w=%d price=(%d,%v,%v) minimum=%d", d, b, w, l, ok, err, s)
				}
				if s == 0 {
					continue
				}
				for room := s - 1; room <= s; room++ {
					if room < uint64(d-1) {
						continue
					}
					want := 1
					for best[b][want] == 0 || best[b][want] > room {
						want++
					}
					z := budgetTestDesign(t, d, b, room)
					if z.Lower != want || z.Cover != want || z.MinimumSplits > best[b][want] {
						t.Fatalf("d=%d B=%d S=%d optimal cover=%d got=%+v", d, b, room, want, z)
					}
				}
			}
		}
	}
}

// Check the complete growth and cyclic-window routine even where the
// public API can take a direct exact shortcut. In particular (32,5,3)
// has a wrapping minimum-weight arc, and (95,4,5) needs an extra slot.
func TestMergeBudgetWindow(t *testing.T) {
	full, spill := 0, 0
	for w := 1; w <= 8; w++ {
		for _, b := range []int{3, 4, 5, 6, 8, 12, 20, 40} {
			cap := budgetSmallTestFrontier(w, b, 100)
			for e := 1; e < len(cap); e++ {
				lo, hi := max(b, cap[e-1]+1), cap[e]
				if lo > hi {
					continue
				}
				last := 0
				for _, d := range []int{lo, (lo + hi) / 2, hi} {
					if d == last {
						continue
					}
					last = d
					p := bracketBudget(w, d, b)
					if p.floor > uint64(e) {
						t.Fatalf("bad price d=%d B=%d w=%d lower=%d minimum=%d", d, b, w, p.floor, e)
					}
					for _, room := range []uint64{p.floor, ^uint64(0)} {
						h := p.makeHierarchy(room)
						c, err := MergeHierarchyTransposeRatio(d, h)
						bill, deg := hierarchyBill(h)
						if err != nil || deg > b || bill > room || c > w+1 || c <= w && bill < uint64(e) || room >= uint64(1)<<62 && c > w {
							t.Fatalf("d=%d B=%d w=%d minimum=%d budget=%d result=(%d,%d,%d) err=%v", d, b, w, e, room, deg, c, bill, err)
						}
						if c > w {
							spill++
						} else {
							full++
						}
					}
				}
			}
		}
	}
	if full == 0 || spill == 0 {
		t.Fatalf("no coverage: full=%d spill=%d", full, spill)
	}
	for n := 2; n <= 33; n++ {
		weights := make([]int, n)
		for i := range weights {
			weights[i] = (i*97 + n*31 + i*i) % 17
		}
		weights[n-1] = 0
		for k := 1; k < n; k++ {
			at, charge := 0, maxBandInt
			for i := 0; i < n; i++ {
				v := 0
				for j := 0; j < k-1; j++ {
					v += weights[(i+j)%n]
				}
				if v < charge {
					at, charge = i, v
				}
			}
			if got := cheapestBudgetArc(weights, k); got != at {
				t.Fatalf("%v k=%d got=%d want=%d", weights, k, got, at)
			}
		}
	}
}

func TestMergeBudgetDomain(t *testing.T) {
	for _, d := range []int{0, 1, 2} {
		z := budgetTestDesign(t, d, maxBandInt, ^uint64(0))
		if z.Cover != 1 || z.Splits != uint64(max(0, d-1)) {
			t.Fatal(z)
		}
	}
	for _, q := range [][2]int{{-1, 2}, {linearMax + 1, 4}, {9, 0}, {3, 1}} {
		if _, err := DesignMergeBudget(q[0], q[1], 42); err != ErrShape {
			t.Fatal(q, err)
		}
		if _, _, err := MergeCoverSplitBound(q[0], q[1], 1); err != ErrShape {
			t.Fatal(q, err)
		}
	}
	if _, err := DesignMergeBudget(30, 3, 28); err != ErrMergeLimit {
		t.Fatal(err)
	}
	if _, _, err := MergeCoverSplitBound(30, 3, 0); err != ErrShape {
		t.Fatal(err)
	}
	// The price oracle is usable without constructing a massive result.
	for _, b := range []int{2, 3, 4, 100, maxBandInt} {
		d := linearMax
		w := degreeCoverRatio(d, budgetDegree(d, b))
		if _, ok, err := MergeCoverSplitBound(d, b, w-1); err != nil || ok {
			t.Fatal(b, w, err)
		}
		prev := ^uint64(0)
		for ; w <= degreeCoverRatio(d, 2); w++ {
			f, ok, err := MergeCoverSplitBound(d, b, w)
			if err != nil || !ok || f > prev || f < uint64(d-1) {
				t.Fatal(d, b, w, prev, f, err)
			}
			prev = f
		}
	}
}

// Compare the two-word threshold logic to exact arithmetic, including
// products above one word and the fine endpoint equal to one grid step.
func TestMergeBudgetArithmetic(t *testing.T) {
	z := func(a uint64) *big.Int { return new(big.Int).SetUint64(a) }
	mul := func(x, y *big.Int) *big.Int { return new(big.Int).Mul(x, y) }
	for _, d := range []int{10, 1000000, linearMax} {
		b := budgetDegree(d, maxBandInt)
		u := uint64(d)
		m := coverMarginal(b - 2)
		tab := newBudgetTable(1, d, b)
		for _, price := range []uint64{0, 1, 2*u - 1, u * m / 2, u*m - 1} {
			for _, fine := range []uint64{0, 1, u / 2, u - 1, u} {
				tab.price, tab.fine = price, fine
				for _, n := range []int{1, d / 2, d - 1} {
					for _, c := range []uint64{0, m, uint64(n) * m / 2, uint64(n)*m - 2} {
						p := budgetPoint{leaves: n, extra: c}
						k := tab.choose(p)
						cmp := func(j int) int {
							lhs := mul(new(big.Int).Add(mul(z(price), z(u)), z(fine)), z(uint64(n)))
							rhs := mul(mul(z(u), z(u)), z(c+coverMarginal(j)))
							return lhs.Cmp(rhs)
						}
						if k < 0 || k > b-2 || k > 0 && cmp(k) < 0 || k < b-2 && cmp(k+1) >= 0 {
							t.Fatalf("d=%d B=%d price=(%d,%d) n=%d c=%d k=%d", d, b, price, fine, n, c, k)
						}
					}
				}
			}
		}
	}
}
