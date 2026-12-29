package rowsum

import (
	"math"
	"testing"
)

func TestPlannerLimits(t *testing.T) {
	if !fitsSplits(40, math.MaxInt64) || fitsSplits(41, math.MaxInt64) || fitsSplits(9, 9841) || !fitsSplits(9, 9842) {
		t.Fatal("split count")
	}
	if fitsMeeting(7, Prices{1, 1}, math.MaxInt64) || !fitsMeeting(7, Prices{1, 5}, 10) || fitsMeeting(7, Prices{1, 5}, 9) {
		t.Fatal("meeting count")
	}
	// The central row contains 48 eligible words, but intersects each
	// other row in only two terms. Never allocate the 2^48 table.
	const m = 49
	a := make([]int8, m*m)
	for j := range m {
		a[j] = 1
		a[j*m] = 1
		a[j*m+j] = 1
	}
	for _, v := range []int8{0, 1} {
		if v == 1 {
			for j := range a {
				a[j] = 1
			}
		}
		for _, p := range []Prices{{1, 0}, {1, 1}, {1, math.MaxUint32}} {
			checkPriced(t, a, m, m, PricedOptions{Prices: p, Budget: math.MaxInt64})
		}
	}
	s := PricedStats{}
	b := pricePlanner{s: &s, price: Prices{1, 0}}
	if _, ok := b.witness(start(1, 1), counts{adds: 1}, false, 0); ok || s.Rejected != 1 {
		t.Fatal("witness check")
	}
}
