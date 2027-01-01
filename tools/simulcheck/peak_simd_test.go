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

func checkPeakAnswer(t *testing.T, r *rowData, w *rowWork, p *peakPlan, j int) peakStats {
	t.Helper()
	for i := range w.dst {
		w.dst[i] = 9999
	}
	st := p.run(r, w, j)
	for i, x := range r.want[j] {
		if w.dst[i] != float32(x) {
			t.Fatal("peak answer", r.m, r.k, r.n, j, i, w.dst[i], x, st)
		}
	}
	if st.changed < st.suspect || st.direct > st.dots || st.dots > r.m*r.n {
		t.Fatal("peak counts", st)
	}
	for i, v := range p.bad {
		if v {
			t.Fatal("lingering lane", i)
		}
	}
	return st
}

func TestPeakProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	gen := rand.New(rand.NewPCG(41357, 9907))
	var count, fallback, changed, direct, scans int
	for iter := range 60 {
		m, n := 1+gen.IntN(42), 1+gen.IntN(161)
		k := []int{1, 257, 512, 513, 768, 769, 1024, 1025, 1152, 2047}[iter%10]
		r := drawRows(rectCase{"peak", m, k, n, uint64(322 + iter)})
		if iter%3 == 1 {
			for i := range r.a {
				r.a[i] = 1
			}
			for j := range r.b {
				for i := range r.b[j] {
					r.b[j][i] = 1 - 2*int8(i%n%2)
					if j == 0 && i/n >= 201 {
						r.b[j][i] = 0
					}
				}
			}
			r.reference()
		}
		w := r.tripleWork()
		for _, room := range []bool{false, true} {
			p := r.peakPlan(room)
			for j := range r.b {
				st := checkPeakAnswer(t, r, w, p, j)
				count++
				if p.carryRows == nil {
					fallback++
				}
				changed += st.changed
				direct += st.direct
				scans += st.rescans
			}
		}
	}
	if min(changed, fallback, direct, scans) == 0 {
		t.Fatal(changed, fallback, direct, scans)
	}
	t.Log("products, pairs, corrections, bypass dots, rescans", count, fallback, changed, direct, scans)
}

func TestPeakUnsafeLanes(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	// One packet. Main and check both leave the exact range in
	// column 0. The second run keeps the main exact but makes a
	// carry too large. Other columns still need ordinary repair.
	const m, k, n = 18, 1024, 137
	for _, high := range []bool{true, false} {
		r := drawRows(rectCase{"peak-guard", m, k, n, 1277})
		clear(r.a)
		for i := range m {
			if !high && i >= 12 {
				continue
			}
			nz := 720
			if i >= 12 {
				nz = 600
			}
			for u := range nz {
				r.a[i*k+u] = 1
			}
		}
		for j, b := range r.b {
			clear(b)
			for i, h := range []int{720, 201, 1, 2, 720} {
				for u := range h {
					b[u*n+[]int{0, 7, 31, 53, 136}[i]] = 1 - 2*int8(j%2)
				}
			}
		}
		r.reference()
		p, w := r.peakPlan(false), r.tripleWork()
		if p.carryRows == nil || len(p.packets) != 1 {
			t.Fatal("unexpected plan")
		}
		for j := range r.b {
			st := checkPeakAnswer(t, r, w, p, j)
			if st.bypass != 2 || st.direct != 36 || st.changed != 6 || st.aux != 2 || high != (st.raw > 0) || !high && st.digits == 0 {
				t.Fatal(high, st)
			}
		}
	}
}

func TestPeakStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_PEAK") != "1" {
		t.Skip("opt-in full study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	fmt.Println("peak-work,case,seed,m,k,n,right,method,base,mod,g,checks,guarded,main_mass,check_mass,macs,pair_macs,rescans,raw,digits,aux,bypass,direct,suspect,changed,dots,ambiguous,spare_checks,spare_changed,spare_dots")
	for _, c := range peakCases() {
		r := drawRows(c)
		w, spare := r.tripleWork(), r.carryRows()
		spare.widen(r)
		for _, room := range []bool{false, true} {
			name := "peak"
			if room {
				name = "room"
			}
			p := r.peakPlan(room)
			if p.carryRows == nil {
				t.Fatal("pair fallback on study input", c.name, name)
			}
			pk := p.packets[0]
			for j := range r.b {
				st := checkPeakAnswer(t, r, w, p, j)
				other := checkCarryAnswer(t, r, w, spare, j)
				macs := func(h int) int64 { return int64(h) * int64(r.k) * int64(r.n) }
				fmt.Printf("peak-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
					c.name, c.seed, r.m, r.k, r.n, j, name, pk.b, pk.m, pk.count, len(p.packets), p.guarded, p.volume, p.maxCheck,
					macs(p.h+len(p.packets)), macs((r.m+1)/2), st.rescans, st.raw, st.digits, st.aux, st.bypass, st.direct,
					st.suspect, st.changed, st.dots, st.ambiguous, len(spare.packets), other.changed, other.dots)
			}
		}
		runtime.GC()
	}
}
