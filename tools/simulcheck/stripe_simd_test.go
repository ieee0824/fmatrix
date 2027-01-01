//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/single"
	"fmt"
	"math/rand/v2"
	"os"
	"runtime"
	"runtime/debug"
	"testing"
)

func checkStripeAnswer(t *testing.T, r *rowData, w *rowWork, p *stripePlan, j int, pair []float32) carryStats {
	t.Helper()
	for i := range w.dst {
		w.dst[i] = -9999
	}
	st := p.run(r, w, j, pair)
	for i, x := range r.want[j] {
		if w.dst[i] != float32(x) {
			t.Fatal("stripe output", r.m, r.k, r.n, j, i, w.dst[i], x, st, p.packet)
		}
	}
	if st.changed < st.suspect || st.dots > 2*p.h*r.m {
		t.Fatal(st)
	}
	return st
}

func TestStripeProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	gen := rand.New(rand.NewPCG(77325, 67133))
	var count, changed, fallback, tail, query, ambiguous int
	for trial := range 84 {
		m, k, n := 1+gen.IntN(10), 1+gen.IntN(2047), 3*(3+gen.IntN(238))
		if trial%9 == 0 {
			m = 1
		}
		if trial%12 == 1 {
			n++
		}
		if trial%8 == 0 {
			k, n = 1024, 1536
		}
		r := drawRows(rectCase{"stripe", m, k, n, uint64(2781 + trial)})
		if trial%3 == 0 {
			for j := range r.b {
				if trial%2 == 0 {
					for i := range r.b[j] {
						r.b[j][i] = 1 - 2*int8(i%n%2)
					}
				} else {
					for i := range r.a {
						r.a[i] = 1 - 2*int8(i/k%2)
					}
				}
			}
			if trial%4 == 0 {
				for i := range r.a {
					r.a[i] = 1
				}
			}
			r.reference()
		}
		w := r.tripleWork()
		for j := range r.b {
			pair := axisFold(w.b[j], k, n)
			for _, g := range []int{4, 12} {
				p := r.stripe(j, g)
				checkStripePlan(t, p, r, j)
				if p.width == 0 {
					fallback++
				} else if p.packet.count*p.q > p.h {
					tail++
				}
				st := checkStripeAnswer(t, r, w, p, j, pair)
				count++
				changed += st.changed
				query += st.dots
				ambiguous += st.ambiguous
			}
		}
	}
	if min(fallback, tail, changed, query) == 0 {
		t.Fatal(count, fallback, tail, changed, query)
	}
	t.Log("products, pairs, short stripes, corrections, dots, ambiguous", count, fallback, tail, changed, query, ambiguous)
}

func TestStripeStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_STRIPE") != "1" {
		t.Skip("opt-in full study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	fmt.Println("stripe-work,case,seed,m,k,n,right,limit,base,mod,g,t,u,checks,peak,provisional,width,macs,pair_macs,suspect,changed,dots,ambiguous,spare_checks,spare_macs,spare_changed,spare_dots")
	for _, c := range stripeCases() {
		r := drawRows(c)
		w, spare := r.tripleWork(), r.carryRows()
		spare.widen(r)
		for j := range r.b {
			pair := axisFold(w.b[j], r.k, r.n)
			left := checkCarryAnswer(t, r, w, spare, j)
			for _, limit := range []int{4, 12} {
				p := r.stripe(j, limit)
				checkStripePlan(t, p, r, j)
				st := checkStripeAnswer(t, r, w, p, j, pair)
				width := p.width
				if width == 0 {
					width = (r.n + 1) / 2
				}
				macs := func(width int) int64 { return int64(width) * int64(r.k) * int64(r.m) }
				pk := p.packet
				fake := 0
				if pk.m > 1 {
					fake = (pk.b/2 + 4) * (pk.u + 1) * ((pk.t - 1) / (pk.m - 1))
				}
				fmt.Printf("stripe-work,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
					c.name, c.seed, r.m, r.k, r.n, j, limit, pk.b, pk.m, pk.count, pk.t, pk.u, p.q, p.peak, fake, width, macs(width), macs((r.n+1)/2), st.suspect, st.changed, st.dots, st.ambiguous, len(spare.packets), int64(spare.h+len(spare.packets))*int64(r.k)*int64(r.n), left.changed, left.dots)
			}
		}
		runtime.GC()
	}
}
