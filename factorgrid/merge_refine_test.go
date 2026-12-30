package factorgrid

import (
	"math/big"
	"slices"
	"testing"
)

func TestMergeDesignBounds(t *testing.T) {
	rows, cert := 0, 0
	for d := 2; d <= 105; d++ {
		type entry struct {
			cost  uint64
			price levelFraction
		}
		var all []entry
		eachSchedule(d, func(w []int, cost uint64) {
			n, r, e := MergeScheduleWorstRatio(d, w)
			if e != nil {
				t.Fatal(d, w, e)
			}
			all = append(all, entry{cost, levelFraction{n, r}})
		})
		slices.SortFunc(all, func(a, b entry) int {
			if a.cost < b.cost || a.cost == b.cost && a.price.less(b.price) {
				return -1
			}
			if a.cost > b.cost || a.cost == b.cost && b.price.less(a.price) {
				return 1
			}
			return 0
		})
		var opt levelFraction
		for _, v := range all {
			if opt.r != 0 && !v.price.less(opt) {
				continue
			}
			opt = v.price
			for _, L := range []int{1, 2, 4, 7, 19, 128} {
				z, e := RefineMergeSchedule(d, v.cost, L)
				if e != nil || z.Splits > v.cost {
					t.Fatal(d, v, L, z, e)
				}
				a, e := scheduleLevels(d, z.Degrees, v.cost)
				if e != nil || a.splits != z.Splits {
					t.Fatal(d, v, L, z, a, e)
				}
				n, r, e := MergeScheduleWorstRatio(d, z.Degrees)
				if e != nil || n != z.Num || r != z.Den {
					t.Fatal(d, v, L, z, n, r, e)
				}
				lo, hi := levelFraction{z.LowerNum, z.LowerDen}, levelFraction{z.Num, z.Den}
				gap := new(big.Rat).Sub(exactFraction(hi.n, hi.r), exactFraction(lo.n, lo.r))
				if opt.less(lo) || hi.less(opt) || gap.Cmp(big.NewRat(1, int64(L))) >= 0 || z.Exact() != (gap.Sign() == 0) {
					t.Fatal(d, v, L, z, opt, gap)
				}
				rows++
				if z.Exact() {
					cert++
				}
			}
		}
	}
	t.Log("checked against enumeration, exact brackets", rows, cert)
	if rows != 8244 || cert != 8016 {
		t.Fatal(rows, cert)
	}
}

func TestMergeDesignLargeCertificates(t *testing.T) {
	for _, v := range []struct {
		d, cost int
		n, r    uint64
		w       []int
	}{
		{128, 351, 6, 1, []int{4, 2, 2, 2, 2, 2}},
		{4096, 12045, 445, 48, []int{3, 2, 2, 8, 18, 3}},
		{65536, 192711, 109, 10, []int{3, 2, 2, 7, 18, 22, 2}},
		{1000000, 2993087, 443, 37, []int{3, 2, 2, 2, 10, 28, 75, 2}},
	} {
		z, e := RefineMergeSchedule(v.d, 3*uint64(v.d), 1024)
		if e != nil || !z.Exact() || z.Num*v.r != z.Den*v.n || z.Splits != uint64(v.cost) || !slices.Equal(z.Degrees, v.w) {
			t.Fatal(v, z, e)
		}
		t.Log("exact design", z)
	}
	if _, e := RefineMergeSchedule(1, 0, 0); e != ErrShape {
		t.Fatal(e)
	}
	if _, e := RefineMergeSchedule(2, 0, 1); e != ErrMergeLimit {
		t.Fatal(e)
	}
	if p, e := RefineMergeSchedule(0, 0, 2); e != nil || !p.Exact() {
		t.Fatal(p, e)
	}
}
