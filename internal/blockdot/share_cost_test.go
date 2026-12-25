//go:build armprobe || chainbench

package blockdot

import (
	"slices"
	"testing"
)

func TestShareNewThresholds(t *testing.T) {
	for _, rule := range []ShareRule{ShareBalanced, ShareA32} {
		p := rule.price()
		minimum := 1 << 30
		for n := 1; n <= 256; n++ {
			if shareBuildA32(n) != shareTestBuild(n) {
				t.Fatal("unrolling", n)
			}
			previous := 0
			for f := 1; f <= 512; f++ {
				raw, dict := 13*f*n, 13*n+45+17*f
				if rule == ShareA32 {
					raw, dict = 73*f*n, 16*shareTestBuild(n)+144*f
				}
				saving := max(0, raw-dict)
				if saving > 0 {
					minimum = min(minimum, n*f)
				}
				if p.marginal(f, n) != saving-previous || p.gain(f, n) != int64(raw-dict) {
					t.Fatal(rule, f, n)
				}
				previous = saving
			}
		}
		if minimum != p.minimum {
			t.Fatal("minimum", rule, minimum)
		}
	}
}

func TestShareA32Tie(t *testing.T) {
	const m, k = 112, 4
	a := make([]int8, m*k)
	for i := range m {
		a[k*i] = 1
		a[k*i+1] = 1
	}
	// Cost per item misses the marginal cost of opening a short loop.
	if 73*m*2 != 144*m+16*14 {
		t.Fatal("not a tie")
	}
	direct := TryShare4(a, m, k, ShareA32)
	picked, choice := PickShare4(a, m, k)
	if direct.StepsA32() != 5040 || picked.StepsA32() != 3266 || choice != Share256 ||
		len(direct.direct) != 2*m || len(picked.table.refs) != m {
		t.Fatal("fixed costs", choice)
	}
	checkShareStream(t, picked, a, choice)
	if p, _ := PickShare4(a[1:], m, k); p != nil {
		t.Fatal("short")
	}
}

func TestShareA32Menu(t *testing.T) {
	shareCases(func(a, b []int8, m, k int, rules []ShareRule) {
		if k > 517 {
			return
		}
		p, choice := PickShare4(a, m, k)
		checkShareStream(t, p, a, choice)
		for _, r := range []ShareRule{ShareDirect, Share256, ShareTraffic, ShareBalanced, ShareA32} {
			q := TryShare4(a, m, k, r)
			if q.StepsA32() < p.StepsA32() || q.StepsA32() == p.StepsA32() &&
				q.Bytes()+4*q.WorkLen4() < p.Bytes()+4*p.WorkLen4() {
				t.Fatal("better plan", choice, r)
			}
		}
		y := make([]int32, 4*m)
		if p.MulGo4(y, b, make([]uint32, p.WorkLen4())) != nil || !slices.Equal(y, jointReference(a, b, m, k)) {
			t.Fatal("product")
		}
		q := TryShare4(a, m, k, ShareBalanced)
		s := TryLatticeShare4(a, m, k, ShareBalanced)
		if q.Bytes() != s.Bytes() || q.WorkLen4() != s.WorkLen4() || !slices.Equal(q.direct, s.direct) ||
			!slices.Equal(q.table.headers, s.table.headers) || !slices.Equal(q.table.size, s.table.size) ||
			!slices.Equal(q.table.refs, s.table.refs) || !slices.Equal(q.table.positions, s.table.positions) {
			t.Fatal("balance plan changed", k)
		}
	})
}
