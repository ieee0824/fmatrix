package factorgrid

import (
	"slices"
	"testing"
)

func TestMergeOptimalDesign(t *testing.T) {
	checked := 0
	for d := 2; d <= 128; d++ {
		type entry struct {
			cost uint64
			n, r uint64
		}
		var all []entry
		eachSchedule(d, func(w []int, cost uint64) {
			n, r, e := MergeScheduleWorstRatio(d, w)
			if e != nil {
				t.Fatal(d, w, e)
			}
			all = append(all, entry{cost, n, r})
		})
		slices.SortFunc(all, func(v, w entry) int {
			if v.cost < w.cost || v.cost == w.cost && v.n*w.r < w.n*v.r {
				return -1
			}
			if v.cost > w.cost || v.cost == w.cost && v.n*w.r > w.n*v.r {
				return 1
			}
			return 0
		})
		var last entry
		for _, v := range all {
			if last.r > 0 && last.n*v.r <= v.n*last.r {
				continue
			}
			z, e := OptimizeMergeSchedule(d, v.cost, 0)
			if e != nil || z.Num*v.r != v.n*z.Den || z.Splits != v.cost {
				t.Fatal(d, v, z, e)
			}
			if last.r > 0 {
				q, e := OptimizeMergeSchedule(d, v.cost-1, 0)
				if e != nil || q.Num*last.r != last.n*q.Den || q.Splits != last.cost {
					t.Fatal(d, last, q, e)
				}
			}
			checked++
			last = v
		}
	}
	t.Log("optimal breakpoints and ties", checked)
}

func TestMergeDesignPrecisionTrap(t *testing.T) {
	// The normalized discrepancy at these parameters is 14/15.
	const d, S, L = 1024, 54433, 119
	a, e := RefineMergeSchedule(d, S, L)
	if e != nil || a.Exact() || a.Num*17 != 84*a.Den || a.LowerNum*15 != 74*a.LowerDen {
		t.Fatal(a, e)
	}
	z, e := OptimizeMergeSchedule(d, S, 0)
	if e != nil || z.Num*15 != 74*z.Den || z.Splits != S {
		t.Fatal(z, e)
	}
	if _, e := OptimizeMergeSchedule(d, S, z.Transitions-1); e != ErrMergeLimit {
		t.Fatal(e)
	}
	if _, e := OptimizeMergeSchedule(d, S, z.Transitions); e != nil {
		t.Fatal(e)
	}
	if _, e := OptimizeMergeSchedule(-1, 0, 0); e != ErrShape {
		t.Fatal(e)
	}
	if _, e := OptimizeMergeSchedule(5, 3, 0); e != ErrMergeLimit {
		t.Fatal(e)
	}
}
