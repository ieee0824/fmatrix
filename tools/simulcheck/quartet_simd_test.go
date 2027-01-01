//go:build goexperiment.simd

package main

import (
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"testing"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func quartetAnswer(t *testing.T, r *rowData, w *rowWork, p *quartetPlan, j int, codes []byte, held bool) quartetStats {
	t.Helper()
	for i := range w.dst {
		w.dst[i] = 9999
	}
	s := p.run(w, j, codes, held)
	checkQuadCounts(t, p, s)
	for i, v := range r.want[j] {
		if w.dst[i] != float32(v) {
			t.Fatal(r.k, p.b, j, i, w.dst[i], v, s)
		}
	}
	return s
}

func TestQuartetAccelerated(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, k := range []int{73, 640, 1024, 1152} {
		r := drawRows(rectCase{"tiny", 192, k, 129, uint64(345 + k)})
		for i := range r.a {
			if i/k%3 == 0 {
				r.a[i] = 1
			}
		}
		for _, b := range r.b {
			for l := range r.k {
				b[l*r.n] = 1
			}
		}
		r.reference()
		masks, w := r.supports(), r.tripleWork()
		for _, b := range []int{quad25, quad32, quadFixedBase(k)} {
			p := r.quartets(b, masks)
			p.table.prepare()
			for j, v := range r.b {
				code := quadCodes(v, k, r.n)
				a := quartetAnswer(t, r, w, p, j, code, true)
				d := quartetAnswer(t, r, w, p, j, code, false)
				if a != d {
					t.Fatal(a, d)
				}
				if testing.AllocsPerRun(4, func() { p.run(w, j, code, true) }) != 0 {
					t.Fatal("allocation", k, b)
				}
			}
		}
	}
}

func TestQuartetStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_QUARTET") != "1" {
		t.Skip("opt-in full study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	fmt.Println("quartet-work,case,seed,m,k,n,right,method,base,macs,pair_macs,words,steps,table_bytes,input_words,build_adds,table_reads,raw_rejects,fast,inspected,wide,common,dots,changed,lanes_checks,stripe_checks")
	for _, tc := range quartetCases() {
		r := drawRows(tc)
		masks, w := r.supports(), r.tripleWork()
		var codes [benchpair.Changes][]byte
		var controls [benchpair.Changes][2]int
		for j, v := range r.b {
			codes[j] = quadCodes(v, r.k, r.n)
			lanes, stripe := r.lanePlan(j, masks, false), r.stripe(j, 12)
			if lanes.stripePlan == nil || stripe.q == 0 {
				t.Fatal("control fallback", tc, j)
			}
			controls[j] = [2]int{lanes.q, stripe.q}
		}
		for i, b := range []int{quad32, quad25, quadFixedBase(r.k)} {
			p := r.quartets(b, masks)
			a := p.table
			a.prepare()
			input, adds, reads := a.charges()
			for j, code := range codes {
				s := quartetAnswer(t, r, w, p, j, code, true)
				record := func(name string, tableBytes int) {
					macs := int64(p.h) * int64(r.k) * int64(r.n)
					fmt.Printf("quartet-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n", tc.name, tc.seed, r.m, r.k, r.n, j, name, b, macs, macs*2, a.words, a.steps, tableBytes, input, adds, reads, s.rejects, s.fast, s.inspected, s.wide, s.common, s.dots, s.changed, controls[j][0], controls[j][1])
				}
				record([]string{"quartet", "simple", "fixed"}[i], len(a.prepared)*256*32)
				if b == quad32 {
					if d := quartetAnswer(t, r, w, p, j, code, false); d != s {
						t.Fatal(tc, j, d, s)
					}
					record("stream", 256*32)
				}
			}
			runtime.GC()
		}
	}
}
