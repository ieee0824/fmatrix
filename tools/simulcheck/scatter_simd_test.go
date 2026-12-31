//go:build goexperiment.simd

package main

import (
	"testing"

	"fmatrix/internal/single"
)

func TestScatterPlans(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, c := range scatterCases() {
		r := drawRows(c)
		q := r.rangePlan(r.triple(true))
		p := r.scatterPlan(q, wideTriples[:])
		full := r.scatterPlan(q, tripleLevels[:])
		if p.base != float32(q.limits.base) {
			t.Fatal("two-level mismatch", p.base, q.limits)
		}
		t.Logf("%s base=%d swaps=%d spans=%d levels=%.0f spans=%d", c.name, q.limits.base, len(q.swaps), len(p.spans), full.base, len(full.spans))
		for _, m := range makeScatter(r) {
			if testing.AllocsPerRun(1, m.Run) != 0 {
				t.Fatal(c.name, m.Name)
			}
		}
	}
}

func TestScatterAliasing(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	// Exercise each of the three aliases, partial groups, repeated
	// destinations with unit row stride, SIMD tails and fallback.
	for _, m := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 31} {
		for _, n := range []int{1, 63, 64, 65, 127, 128, 131} {
			r := drawRows(rectCase{"edge", m, 176, n, 574})
			height := (m + 2) / 3
			for _, k := range []int{161, 174, 175} {
				for i := range r.a {
					row, col := i/r.k, i%r.k
					count := 150
					if row%height == 0 && (row < height || height > 1 && row < 2*height || height >= 3) {
						count = k
					}
					r.a[i] = 0
					if col < count {
						r.a[i] = int8(1 - 2*((col+row)%3%2))
					}
				}
				r.reference()
				plan := r.rangePlan(r.triple(true))
				if plan.limits.base != map[int]int{161: 322, 174: 310, 175: 0}[k] {
					t.Fatal(m, n, k, plan.limits)
				}
				makeScatter(r)
			}
		}
	}
}

// Sweep all signed output digits. Alternate which result row holds
// the packed value to exercise all three aliases in the direct reader.
func TestScatterLevelsDomain(t *testing.T) {
	var checked int64
	for _, d := range tripleLevels {
		w := 2*d.low + 1
		l, m, h := make([]float32, w*w), make([]float32, w*w), make([]float32, w*w)
		for high := -d.high; high <= d.high; high++ {
			src := [3][]float32{l, m, h}[(high+d.high)%3]
			for i := range src {
				src[i] = float32(i%w - d.low + d.base*(i/w-d.low+d.base*high))
			}
			splitWide3To(l, m, h, src, float32(d.base))
			for i := range src {
				if l[i] != float32(i%w-d.low) || m[i] != float32(i/w-d.low) || h[i] != float32(high) {
					t.Fatal(d, high, i, l[i], m[i], h[i])
				}
			}
			checked += int64(len(src))
		}
	}
	if checked != 1128888602 {
		t.Fatal(checked)
	}
}

func TestScatterAllLevels(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, d := range tripleLevels {
		r := drawRows(rectCase{"levels", 9, 255, 71, 574})
		for i := range r.a {
			row, j := i/r.k, i%r.k
			count := d.low
			if row%3 == 0 {
				count = d.high
			}
			r.a[i] = 0
			if j < count {
				r.a[i] = int8(1 - 2*((i+row)%5%2))
			}
		}
		q := r.rangePlan(r.triple(true))
		full := r.scatterPlan(q, tripleLevels[:])
		if full.base != float32(d.base) {
			t.Fatal(d, full.base)
		}
		r.reference()
		makeScatter(r)
	}
}
