//go:build chainbench

package blockdot

import (
	"reflect"
	"testing"
)

func (s *pricedColumns) pack(price sharePrice) (*Share4, int64) {
	for i, row := range s.sizes {
		s.groups[i] = shareGroup{items: row.count}
	}
	ends, cost := sharePlan(s.ptr, s.ids, len(s.hdr), 256, price)
	p := &Share4{table: Cut4{m: s.m, k: s.k}}
	if !p.encode(s.ptr, s.ids, ends, s.hdr, s.groups, price) {
		return nil, cost
	}
	return p, cost
}

// Compare the inexpensive summaries with the earlier full encoding,
// including ties, empty rows, signed groups and continuation headers.
func TestEstimateShare4(t *testing.T) {
	if TryPrunedShare4([]int8{1}, 1, 1, ShareAfter) != nil ||
		TryPrunedShare4([]int8{1}, 1, 1, ShareSorted) != nil ||
		TryPrunedShare4(nil, 0, 0, ShareA32) != nil {
		t.Fatal("unsupported rule")
	}
	shareCases(func(a, b []int8, m, k int, _ []ShareRule) {
		if k > 517 && m > 1 {
			return
		}
		s := newPricedColumns(a, m, k).estimator()
		baseline, oldRule := PickShare4(a, m, k)
		short, rule := PickPrunedShare4(a, m, k)
		if oldRule != rule || !reflect.DeepEqual(short, baseline) {
			t.Fatal("different menu", k)
		}
		for _, r := range []ShareRule{Share256, ShareTraffic, ShareBalanced, ShareA32, ShareGuarded} {
			old := TryShare4(a, m, k, r)
			if !reflect.DeepEqual(old, TryPrunedShare4(a, m, k, r)) {
				t.Fatal("prune", k, r)
			}
			checkEstimate(t, s, r.price())
		}
		for _, a := range []int{1, 2, 13, 32, 55, 64, 96, 128} {
			checkEstimate(t, s, adjustedPrice(a))
		}
	})
}

func checkEstimate(t *testing.T, s *shareEstimator, p sharePrice) {
	t.Helper()
	actual := s.estimate(p)
	original, cost := s.pack(p)
	if actual.cost != cost || !reflect.DeepEqual(original, s.emit(actual)) {
		t.Fatal("different schedule", s.m, s.k, p, actual, cost)
	}
}
