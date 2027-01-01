//go:build goexperiment.simd

package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"runtime"
	"runtime/debug"
	"testing"

	"fmatrix/internal/single"
)

func checkLaneStats(t *testing.T, s peakStats, k int) {
	t.Helper()
	if s.certified > s.attempts || s.attempts > s.raw+s.digits || s.byWeight > s.certified || s.words < s.intersections || s.words > s.intersections*((k+63)/64) {
		t.Fatal("invalid witness counts", s)
	}
}

func checkLaneAnswer(t *testing.T, r *rowData, w *rowWork, j int, p *lanePlan, pair []float32) peakStats {
	t.Helper()
	for i := range w.dst {
		w.dst[i] = 9999
	}
	st := p.run(r, w, j, pair)
	checkLaneStats(t, st, r.k)
	for i, x := range r.want[j] {
		if w.dst[i] != float32(x) {
			t.Fatal("lanes", r.m, r.k, r.n, j, i, x, w.dst[i], st)
		}
	}
	for _, v := range p.bad {
		if v {
			t.Fatal("stale bit")
		}
	}
	if st.changed < st.suspect || st.direct > st.dots || st.dots > r.m*r.n {
		t.Fatal(st)
	}
	return st
}

func TestLanesProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	g := rand.New(rand.NewPCG(931, 7019))
	ok, fallback := 0, 0
	for trial := range 70 {
		k := []int{1, 257, 512, 513, 768, 769, 1024, 1025, 1152, 2047}[trial%10]
		n := 3 * (1 + g.IntN(114))
		if trial%6 == 2 {
			n--
		}
		r := drawRows(rectCase{"lanes", 1 + g.IntN(23), k, n, uint64(714 + trial)})
		w, m := r.tripleWork(), r.supports()
		for _, room := range []bool{false, true} {
			left := r.packedPeak(false, m, room)
			for j := range r.b {
				pair := axisFold(w.b[j], r.k, r.n)
				checkLaneStats(t, checkPeakAnswer(t, r, w, left, j), r.k)
				right := r.lanePlan(j, m, room)
				if right.stripePlan == nil {
					fallback++
				} else {
					ok++
				}
				checkLaneAnswer(t, r, w, j, right, pair)
			}
		}
	}
	if ok == 0 || fallback == 0 {
		t.Fatal(ok, fallback)
	}
	t.Log("admitted, fallback", ok, fallback)
}

func TestLanesExceptions(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	const k, n = 1024, 288
	r := drawRows(rectCase{"exceptions", 4, k, n, 1880})
	clear(r.a)
	for i := range k {
		if i < 730 {
			r.a[i] = 1
		}
		if i < 201 {
			r.a[k+i] = 1
		}
		if i >= 294 {
			r.a[2*k+i] = 1
		}
		if i >= 587 && i < 730 {
			r.a[2*k+i] = -1
		}
	}
	for j, b := range r.b {
		clear(b)
		for l := range 730 {
			for col := range n {
				if l < 600 || col >= 2*n/3 {
					b[l*n+col] = 1 - 2*int8(j%2)
				}
			}
		}
	}
	r.reference()
	w, m := r.tripleWork(), r.supports()
	for j := range r.b {
		p := r.lanePlan(j, m, false)
		if p.stripePlan == nil || p.room {
			t.Fatal("must enter tighter policy")
		}
		for range 2 {
			st := checkLaneAnswer(t, r, w, j, p, nil)
			if min(st.direct, st.byWeight, st.words, st.certified-st.byWeight, st.changed, st.aux) == 0 {
				t.Fatal(st)
			}
		}
	}
}

func TestLanesStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_LANES") != "1" {
		t.Skip("opt-in full study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	fmt.Println("lanes-work,case,seed,m,k,n,right,method,base,mod,g,u,checks,macs,pair_macs,wide_check,room,rescans,raw,digits,aux,attempts,by_weight,certified,intersections,words,bypass,direct,suspect,changed,dots,ambiguous,stripe_checks")
	for _, fixed := range []bool{true, false} {
		cases := lanesCases()
		if fixed {
			cases = peakCases()
		}
		for _, tc := range cases {
			r := drawRows(tc)
			w, masks := r.tripleWork(), r.supports()
			peak, witness, solo := r.peakPlan(false), r.packedPeak(false, masks, false), r.packedPeak(false, masks, true)
			for j := range r.b {
				stripe := r.stripe(j, 12)
				mac := func(height int) int64 { return int64(height) * int64(r.k) * int64(r.n) }
				record := func(name string, pk carryPacket, q int, wide, room bool, s peakStats) {
					checkLaneStats(t, s, r.k)
					fmt.Printf("lanes-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%t,%t,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
						tc.name, tc.seed, r.m, r.k, r.n, j, name, pk.b, pk.m, pk.count, pk.u, q, mac(r.m/3+q), mac(r.m/2), wide, room,
						s.rescans, s.raw, s.digits, s.aux, s.attempts, s.byWeight, s.certified, s.intersections,
						s.words, s.bypass, s.direct, s.suspect, s.changed, s.dots, s.ambiguous, stripe.q)
				}
				for i, p := range []*peakPlan{peak, witness, solo} {
					if p.carryRows == nil {
						t.Fatal("left fallback", tc, i)
					}
					s := checkPeakAnswer(t, r, w, p, j)
					record([]string{"peak", "witness", "solo"}[i], p.packets[0], len(p.packets), p.wideCheck, false, s)
				}
				if fixed {
					continue
				}
				for i, room := range []bool{false, true} {
					p := r.lanePlan(j, masks, room)
					if p.stripePlan == nil {
						t.Fatal("right fallback", tc, i, j)
					}
					s := checkLaneAnswer(t, r, w, j, p, nil)
					record([]string{"lanes", "broad"}[i], p.packet, p.q, true, p.room, s)
				}
			}
			runtime.GC()
		}
	}
}
