//go:build chainbench

package blockdot

import (
	"math"
	"reflect"
	"testing"
)

func TestRowMenu(t *testing.T) {
	if PickRowShare4(nil, 1, 2) != nil || TryTradeShare4([]int8{1}, 1, 1, math.MaxInt, true) != nil ||
		TryTradeShare4([]int8{1}, 1, 1, 2, true) != nil {
		t.Fatal("invalid")
	}
	shareCases(func(a, b []int8, m, k int, _ []ShareRule) {
		if k > 517 && m > 1 {
			return
		}
		s := newPricedColumns(a, m, k)
		est := s.estimator()
		best := TryShare4(a, m, k, ShareDirect)
		consider := func(p *Share4) {
			if p.StepsA32() < best.StepsA32() || p.StepsA32() == best.StepsA32() &&
				p.Bytes()+4*p.WorkLen4() < best.Bytes()+4*best.WorkLen4() {
				best = p
			}
		}
		for _, r := range []ShareRule{ShareTraffic, ShareA32} {
			consider(TryShare4(a, m, k, r))
		}
		for _, r := range []RowRule{RowPair, RowDisjoint} {
			prices, _ := s.rowPrices(r)
			ends, total := s.rowPlan(prices)
			score := est.tally(ends, total, sharePrice{}, prices)
			v := s.rowQuote(r)
			if !reflect.DeepEqual(v.Plan, s.emit(score)) {
				t.Fatal(k, r, "different emitted plan")
			}
			consider(v.Plan)
		}
		if !reflect.DeepEqual(best, PickRowShare4(a, m, k)) {
			t.Fatal(k, "wrong choice")
		}
	})
}

func TestShareTradeLimits(t *testing.T) {
	a := regretInstance(16, 6, 71, 3)
	const k = 96
	m := len(a) / k
	for _, pair := range []struct {
		target, table int
		near          bool
	}{
		{117300, 196608, false}, {117300, 98, true}, {120870, 196608, true},
		{120800, (k + 2) * 1785, true},
	} {
		u := TryTradeShare4(a, m, k, pair.table, pair.near)
		if u == nil || u.Bytes()+4*u.WorkLen4() != pair.target {
			t.Fatal(pair)
		}
		v := TryBudgetShare4(a, m, k, pair.target, 4<<20)
		if !reflect.DeepEqual(u, v) {
			t.Fatal("caps", pair)
		}
	}
}
