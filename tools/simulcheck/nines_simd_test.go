//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/single"
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"testing"
)

func TestNinesStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_NINES") != "1" {
		t.Skip("opt-in study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	fmt.Println("nines-work,case,seed,m,k,n,right,method,checks,macs,pair_macs,updates,pending,intersections,mismatch,singles,unresolved,dots,fallback,stripe_checks,scaled_checks")
	for _, tc := range ninesCases() {
		r := drawRows(tc)
		w, m := r.tripleWork(), r.supports()
		for j := range r.b {
			pair := axisFold(w.b[j], r.k, r.n)
			stripe, scaled := r.stripe(j, 12), r.scaledPlan(j, m, false)
			for i, name := range []string{"middle", "eight", "nines", "tight"} {
				p := r.middleAs(j, m, i >= 2, i%2 == 0)
				s := checkMiddleAnswer(t, r, w, p, j, middleSmart, pair)
				width, updates := p.width, p.h-p.q
				if s.fallback {
					width, updates = r.n/2, 0
				}
				mac := func(n int) int64 { return int64(n) * int64(r.m) * int64(r.k) }
				fmt.Printf("nines-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%t,%d,%d\n",
					tc.name, tc.seed, r.m, r.k, r.n, j, name, p.q, mac(width), mac(r.n/2), updates, len(p.pending), s.intersections, s.mismatch, s.singles, s.unresolved, s.dots, s.fallback, stripe.q, scaled.q)
			}
		}
		runtime.GC()
	}
}
