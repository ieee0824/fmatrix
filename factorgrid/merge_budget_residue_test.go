package factorgrid

import "testing"

func budgetTestSplits(t *testing.T, d, b, w int, checks uint64) MergeSplitDesign {
	t.Helper()
	z, err := OptimizeMergeSplits(d, b, w, checks)
	if err != nil {
		t.Fatalf("d=%d B=%d w=%d err=%v", d, b, w, err)
	}
	c, err := MergeHierarchyTransposeRatio(d, z.Hierarchy)
	f, ok, e := MergeCoverSplitBound(d, b, w)
	if c != z.Cover || c > w || z.Degree > b || z.PriceLower != f || !ok || err != nil || e != nil ||
		z.Splits != budgetSmallTestSplits(z.Hierarchy) || z.Lower < z.PriceLower || z.Lower > z.Splits ||
		z.Recovered && (!z.Residue || !z.Exact()) || z.Exact() != (z.Splits == z.Lower) {
		t.Fatalf("d=%d B=%d w=%d price=%d lower=%d achieved=%d cover=%d degree=%d err=%v", d, b, w, z.PriceLower, z.Lower, z.Splits, c, z.Degree, err)
	}
	return z
}

func TestMergeResidueBounds(t *testing.T) {
	for _, q := range []struct {
		d, b, w              int
		price, relaxed, want uint64
	}{
		{39, 4, 4, 7, 8, 8},
		{95, 4, 5, 20, 21, 21},
		{1310, 3, 9, 13, 14, 14},
		{174, 4, 6, 15, 15, 16},
		{778, 4, 8, 28, 29, 30},
	} {
		d, b, w := q.d, q.b, q.w
		h := budgetTestSplits(t, d, b, w, 0)
		p := bracketBudget(w, d, b)
		g := p.graph()
		dist, _ := g.shortest((d-p.lo.total.leaves)%g.pivot.delta, 1<<24)
		if dist == infinitePenalty || p.floor != q.price || p.residueLower(dist) != q.relaxed {
			t.Fatalf("wrong relaxation %+v: %d %d", q, p.floor, dist)
		}
		base := uint64(d - 1)
		if h.Lower < base+q.relaxed || h.Lower > base+q.want || h.Splits < base+q.want ||
			q.want == q.relaxed && !h.Exact() {
			t.Fatalf("d=%d price=%d lower=%d upper=%d", d, h.PriceLower, h.Lower, h.Splits)
		}
		plain := budgetTestSplits(t, d, b, w, 1)
		if plain.Residue || plain.Recovered || plain.Lower > base+q.want || plain.Splits < base+q.want {
			t.Fatal(q)
		}
	}
}

func TestMergeResidueAgainstFrontier(t *testing.T) {
	count, hit, exact := 0, 0, 0
	for w := 1; w <= 8; w++ {
		for _, b := range []int{3, 4, 5, 6, 8, 12, 20, 40} {
			cap := budgetSmallTestFrontier(w, b, 100)
			for e := 1; e < len(cap); e++ {
				l, r := max(b, cap[e-1]+1), cap[e]
				if l > r {
					continue
				}
				last := 0
				for _, d := range []int{l, (l + r) / 2, r} {
					if d == last {
						continue
					}
					last = d
					z := budgetTestSplits(t, d, b, w, 0)
					want := uint64(d - 1 + e)
					if z.Lower > want || z.Splits < want || !z.Residue {
						t.Fatalf("d=%d B=%d w=%d true minimum=%d got=[%d,%d]", d, b, w, want, z.Lower, z.Splits)
					}
					if z.PriceLower == want {
						hit++
					}
					if z.Exact() {
						exact++
					}
					count++
				}
			}
		}
	}
	if count != 5733 || hit != 4308 {
		t.Fatal(count, hit)
	}
	t.Logf("bracketed %d cases; price exact on %d; certified witnesses on %d", count, hit, exact)
}

func TestMergeResidueMillion(t *testing.T) {
	if testing.Short() {
		t.Skip("one million leaves")
	}
	const d = 1000000
	// 82 is enough for the witness under both 32- and 64-bit limits.
	z := budgetTestSplits(t, d, 16384, 10, 0)
	if !z.Exact() || z.Splits != 2361736 || !z.Recovered || z.Num != 340 || z.Den != 181 || z.Modulus != 181 || z.Degree != 82 {
		t.Fatalf("splits=%d lower=%d recovered=%v theta=%d/%d mod=%d B=%d", z.Splits, z.Lower, z.Recovered, z.Num, z.Den, z.Modulus, z.Degree)
	}
	if f, ok, err := MergeCoverSplitBound(d, 16384, 9); !ok || err != nil || f != 3599911 {
		t.Fatal(f, ok, err)
	}
	if f, ok, err := MergeCoverSplitBound(d, 81, 10); !ok || err != nil || f <= z.Splits {
		t.Fatal(f, ok, err)
	}
	q := budgetTestDesign(t, d, 16384, 3*d)
	if q.Cover != 10 || q.Lower != 10 || q.MinimumSplits != z.Splits {
		t.Fatalf("got %d..%d bound=%d", q.Lower, q.Cover, q.MinimumSplits)
	}
}

func TestMergeResidueDomain(t *testing.T) {
	for _, q := range [][3]int{{0, 2, 1}, {1, 2, 1}, {2, 2, 1}, {19, 2, 20}, {100, 20, maxBandInt}} {
		z := budgetTestSplits(t, q[0], q[1], q[2], 1)
		if !z.Exact() || z.Residue || z.Splits != uint64(max(0, q[0]-1)) {
			t.Fatal(q)
		}
	}
	for _, q := range [][3]int{{-1, 2, 1}, {linearMax + 1, 4, 3}, {9, 0, 2}, {3, 1, 1}, {3, 2, 0}} {
		if _, err := OptimizeMergeSplits(q[0], q[1], q[2], 10); err != ErrShape {
			t.Fatal(q, err)
		}
	}
	if _, err := OptimizeMergeSplits(31, 2, 4, 0); err != ErrMergeLimit {
		t.Fatal(err)
	}
	if (MergeSplitDesign{}).Exact() {
		t.Fatal("empty result marked exact")
	}
	if got := movePenalty(1<<50, 1<<41, 1<<49, 1<<42); got != 0 {
		t.Fatal(got)
	}
	if got := movePenalty(1<<50, 1<<41, 1<<48, 1<<42); got != infinitePenalty {
		t.Fatal(got)
	}
}
