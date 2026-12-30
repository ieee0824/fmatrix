package factorgrid

import "testing"

// Lower bounds use the same cap on reduced cost in both directions.
// The cases include an empty reverse band, an optimistic price unfit
// for any tree, and an attainable price requiring mirror pooling.
func TestMergeComplementBands(t *testing.T) {
	const room = 1 << 24
	for _, q := range []struct {
		d, b, w          int
		k, old, rev, fee uint64
	}{
		{36342, 59, 6, 32, 32, infinitePenalty, 0},
		{36342, 59, 6, 62, 32, 44, 396463},
		{36343, 59, 6, 39, 21, 33, 396477},
		{29612, 23, 9, 229, 229, 229, 20575},
		{573, 5, 7, 3, 1, 3, 108},
		{159909, 64, 7, 76, 31, 58, 1207848},
	} {
		p := bracketBudget(q.w, q.d, q.b)
		old := p.band(q.k, room, false)
		if old == nil || old.prepare(room) == 0 {
			t.Fatal(q)
		}
		if best, _, _, _ := old.solve(); best != q.old {
			t.Fatalf("original band %+v got %d", q, best)
		}
		rev, charge := p.complementBand(q.k, room)
		if rev == nil || charge == 0 || charge > room {
			t.Fatal(q, charge)
		}
		best, edits, proxy, drops := rev.solve()
		if best != q.rev {
			t.Fatalf("complement %+v got %d", q, best)
		}
		if best == infinitePenalty {
			continue
		}
		if p.residueLower(best) != q.fee {
			t.Fatal(q, p.residueLower(best))
		}
		copies := rev.recoverCopies(edits, proxy, drops, q.fee)
		if copies == nil {
			t.Fatalf("failed reconstruction %+v", q)
		}
		h := p.lo.realize(copies)
		c, err := MergeHierarchyTransposeRatio(q.d, h)
		if err != nil || c > q.w || budgetSmallTestSplits(h) != uint64(q.d-1)+q.fee {
			t.Fatalf("invalid hierarchy %+v cover=%d err=%v", q, c, err)
		}
	}
}

func TestMergeComplementRefine(t *testing.T) {
	const checks = 1 << 24
	for _, q := range [][4]int{
		{36342, 59, 6, 396463}, {36343, 59, 6, 396477},
		{29612, 23, 9, 20575}, {159909, 64, 7, 1207848},
	} {
		d, b, w, extra := q[0], q[1], q[2], q[3]
		p := bracketBudget(w, d, b)
		g := p.graph()
		target := (d - p.lo.total.leaves) % g.pivot.delta
		dist, _ := g.shortest(target, checks)
		if dist == infinitePenalty {
			t.Fatal(q)
		}
		room := uint64(checks)
		if target != 0 {
			room -= uint64(g.pivot.delta) * uint64(g.pivot.delta+len(g.edges))
		}
		base := uint64(d - 1)
		z := MergeSplitDesign{Lower: base + p.residueLower(dist), PriceLower: base + p.floor}
		h := p.refineWithComplement(&z, room)
		if !z.Balanced || z.BandChecks > room || z.Lower != base+uint64(extra) ||
			budgetSmallTestSplits(h) != z.Lower {
			t.Fatalf("d=%d lower=%d checks=%d balanced=%v", d, z.Lower, z.BandChecks, z.Balanced)
		}
	}
}

func TestMergeComplementLimits(t *testing.T) {
	// A preceding band has already excluded 65. A more generous
	// complement relaxes back to 65 and cannot invalidate that proof.
	p := bracketBudget(7, 489, 5)
	const certified = 488 + 66
	for _, room := range []uint64{0, 7, 8, 64, 300, 1 << 24} {
		z := MergeSplitDesign{PriceLower: 488 + p.floor, Lower: certified, BandChecks: 7}
		h := p.refineComplement(&z, room)
		if z.Lower != certified || z.BandChecks < 7 || z.BandChecks > max(room, 7) ||
			h != nil && budgetSmallTestSplits(h) != certified {
			t.Fatal(room, z.Lower, z.BandChecks)
		}
	}
	// A negative recovered take must never reach balance.
	q := bracketBudget(5, 135, 6)
	b, _ := q.complementBand(2, 1<<24)
	if b == nil || b.shift == 0 {
		t.Fatal("expected extra parent slots")
	}
	if z := b.recoverCopies(make([]int64, len(b.held)), 0, 0, 74); z != nil {
		t.Fatal("accepted negative take")
	}
	// Neither call may allocate a table proportional to d.
	large := bracketBudget(20, linearMax, 32)
	for _, k := range []uint64{0, uint64(linearMax), uint64(linearMax) + 1} {
		b, cost := large.complementBand(k, 1<<14)
		if cost > 1<<14 || b == nil && cost != 0 ||
			b != nil && (k > uint64(linearMax) || b.goal < 0 || b.goal > 2*linearMax ||
				b.lo > 0 || b.hi < 0 || b.hi-b.lo+1 > 1<<14) {
			t.Fatal(k, cost)
		}
	}
}

// The true optimum fits the complement even if its chosen path
// cannot be replayed. Check this against an independent convolution
// of budget frontiers, not against the forward relaxation.
func TestMergeComplementFrontier(t *testing.T) {
	for w := 2; w <= 7; w++ {
		for b := 3; b <= 8; b++ {
			cap := budgetSmallTestFrontier(w, b, 60)
			for fee := 1; fee < len(cap); fee++ {
				for d := max(b, cap[fee-1]+1); d <= min(800, cap[fee]); d++ {
					p := bracketBudget(w, d, b)
					k := p.rate.r*(uint64(fee)-p.lo.total.extra) -
						p.rate.n*uint64(d-p.lo.total.leaves)
					rev, _ := p.complementBand(k, 1<<24)
					if rev == nil {
						t.Fatal(d, b, w, k)
					}
					best, edits, proxy, drops := rev.solve()
					if best > k {
						t.Fatalf("lost feasible d=%d B=%d w=%d optimum=%d got %d", d, b, w, k, best)
					}
					copies := rev.recoverCopies(edits, proxy, drops, p.residueLower(best))
					if copies != nil && (best != k || budgetSmallTestSplits(p.lo.realize(copies)) != uint64(d-1+fee)) {
						t.Fatalf("false certificate d=%d B=%d w=%d best=%d optimum=%d", d, b, w, best, k)
					}
				}
			}
		}
	}
}
