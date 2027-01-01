//go:build goexperiment.simd

package main

import (
	"testing"

	"fmatrix/internal/single"
)

func TestRangePlans(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, c := range rangeCases() {
		r := drawRows(c)
		p := r.rangePlan(r.triple(true))
		t.Logf("%s base=%d swaps=%d", c.name, p.limits.base, len(p.swaps))
		for _, method := range makeRange(r) {
			if testing.AllocsPerRun(1, method.Run) != 0 {
				t.Fatal(method.Name)
			}
		}
	}
}

func TestRangeBounds(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, m := range []int{1, 2, 3, 4, 5, 13} {
		r := drawRows(rectCase{"edge", m, 192, 131, 570})
		for j, b := range r.b {
			for i := range b {
				b[i] = 1 - 2*int8((j+i%r.n)%2)
			}
		}
		for _, test := range [][3]int{{160, 161, 322}, {154, 174, 310}, {154, 175, 0}, {154, 192, 0}} {
			clear(r.a)
			for i := range m {
				for j := range test[0] {
					r.a[i*r.k+j] = 1
				}
			}
			for j := range test[1] {
				r.a[j] = 1
			}
			r.reference()
			p := r.rangePlan(r.triple(true))
			if p.limits.base != test[2] {
				t.Fatal(m, test, p.limits)
			}
			makeRange(r)
		}
	}
}
