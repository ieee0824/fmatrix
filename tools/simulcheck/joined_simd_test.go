//go:build goexperiment.simd

package main

import (
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"runtime"
	"runtime/debug"
	"testing"

	"fmatrix/internal/single"
)

func TestJoinedPrediction(t *testing.T) {
	rng := rand.New(rand.NewPCG(11, 601))
	n := 0
	for _, k := range []int{512, 640, 768, 1024} {
		for _, short := range []bool{false, true} {
			v, d := joinChoice(k, short)
			for h := 2; h <= 500; h++ {
				s := v.checkWidth(h)
				p := &joinedPlan{couplePlan: &couplePlan{v: v, h: h, span: s}, layout: d}
				x, y, check := make([]float32, 3*h), make([]float32, 3*h), make([]float32, s)
				for i := range x {
					x[i] = float32(rng.IntN(2049) - 1024)
					y[i] = float32(rng.IntN(41) - 20)
				}
				for j := range check {
					check[j] = float32(d.predict(v.a, h, s, j, x, y)) * scaledUnit
				}
				if p.mismatch(x, y, check) {
					t.Fatal(k, h, short, "mismatch")
				}
				for i := range d.count {
					j := i * s
					if j >= h {
						break
					}
					loc := d.pick[i]*h + j
					x[loc]++
					if !p.mismatch(x, y, check) {
						t.Fatal(k, h, short, "missed", j)
					}
					x[loc]--
					n++
				}
				check[s-1] = float32(math.NaN())
				if !p.mismatch(x, y, check) {
					t.Fatal(k, h, short, "NaN")
				}
				for i := range check {
					check[i] = (1<<24 - 1) * scaledUnit
				}
				for i := range h {
					y[2*h+i], y[h+i], y[i] = 1024, -1024, 1024
				}
				if !p.mismatch(x, y, check) {
					t.Fatal(k, h, short, "overshoot")
				}
			}
		}
	}
	t.Log("single errors", n)
}
func TestJoinedProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	var overflow, linked, fallback, repairs int
	for trial, k := range []int{1, 384, 448, 512, 513, 640, 768, 800, 1024} {
		r := drawRows(rectCase{"trial", 6, k, 3 * (2 + trial*17), uint64(600 + trial)})
		for j := range r.b[0] {
			r.b[0][j] = 1
			if (j/r.n)%2 == 0 {
				r.b[1][j] = 1
			} else {
				r.b[1][j] = -1
			}
		}
		for _, extra := range []bool{false, true} {
			v, _ := joinChoice(k, extra)
			for _, heavy := range []bool{false, true} {
				for i := range r.a {
					a := int8(0)
					if i%k < min(k, v.a-1) {
						a = 1
					}
					if heavy {
						a = 1
					}
					r.a[i] = a
				}
				r.reference()
				w := r.partWork()
				for _, p := range []*joinedPlan{r.joinedPlan(extra, false), r.joinedPlan(extra, true)} {
					for j := range r.b {
						for _, square := range []bool{false, true} {
							for i := range w.dst {
								w.dst[i] = 9999
							}
							s := p.runJoined(w, j, square)
							checkPartOutput(t, r, w, j, "joined")
							if s.fallback {
								fallback++
							}
							repairs += s.paired
							overflow += s.miss
							linked += s.linked
						}
					}
				}
			}
		}
	}
	if fallback == 0 || repairs == 0 || overflow == 0 {
		t.Fatal(fallback, repairs, overflow)
	}
	t.Log("fallback, direct paired, nonfinite, linked", fallback, repairs, overflow, linked)
}

// A local range test alone does not rule out a whole digit slipping
// into y1. The shifted value must be caught by the shared observation.
func TestJoinedAmbiguous(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, k := range []int{768, 1024} {
		v, _ := joinChoice(k, false)
		r := drawRows(rectCase{"linked", 2, k, 3 * 81, 15})
		clear(r.a)
		for i := 0; i <= v.b/2; i++ {
			r.a[k+i] = 1
		}
		for j := range r.b[0] {
			if j%r.n < r.n/3 {
				r.b[0][j] = 1
			} else {
				r.b[0][j] = 0
			}
		}
		r.reference()
		w, p := r.partWork(), r.joinedPlan(false, false)
		s := p.runJoined(w, 0, false)
		if s.local != 0 || s.groups != p.span || s.linked != p.h || s.paired != p.h || s.low != 0 {
			t.Fatal(k, s, p.h, p.span)
		}
		checkPartOutput(t, r, w, 0, "linked")
	}
}

func TestJoinedStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_JOINED") != "1" {
		t.Skip("opt-in study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	fmt.Println("joined-work,case,seed,m,k,n,right,method,a,b,t,period,span,peak,main_macs,check_macs,extra_macs,left_scalars,right_scalars,backup_bytes,scratch_bytes,local,miss,groups,check_bad,linked,paired,low,dots,fallback")
	shapes := map[[3]int]bool{}
	for _, tc := range joinedCases() {
		r := drawRows(tc)
		w := r.partWork()
		a, b := r.couplePlan(false), r.couplePlan(true)
		c, d, e := r.joinedPlan(false, false), r.joinedPlan(true, false), r.joinedPlan(false, true)
		for _, width := range []int{2 * a.h, a.span, b.span, c.width, d.width, e.span} {
			key := [3]int{a.rows, a.k, width}
			if width > 0 && !shapes[key] {
				checkScaledKernel(t, a.rows, a.k, width)
				shapes[key] = true
			}
		}
		for j := range r.b {
			for idx, name := range []string{"couple", "extra", "joined", "short", "split", "square"} {
				p := []*couplePlan{a, b, c.couplePlan, d.couplePlan, e.couplePlan, c.couplePlan}[idx]
				for i := range w.dst {
					w.dst[i] = 9999
				}
				var s coupleStats
				if idx < 2 {
					s = p.run(w, j, coupleNormal)
				} else {
					chosen := []*joinedPlan{c, d, e, c}[idx-2]
					s = chosen.runJoined(w, j, idx == 5)
				}
				checkPartOutput(t, r, w, j, name)
				raw := int64(p.rows) * int64(r.k)
				main, aux := raw*int64(2*p.h), raw*int64(p.span)
				left := len(p.pairs)
				if p.span > 0 && idx < 2 {
					left += p.rows * p.k
				}
				if s.fallback {
					main = raw * int64(2*r.n)
					aux = 0
				}
				extra := int64(s.dots) * int64(r.k)
				scratch := 4 * (len(p.scratch) + len(p.check) + len(p.good))
				fmt.Printf("joined-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%t\n",
					tc.name, tc.seed, r.m, r.k, r.n, j, name, p.v.a, p.v.b, p.v.t, p.v.g, p.span, p.peak, main, aux, extra, left,
					len(p.packed[j])+len(p.aux[j]), len(p.codes[j]), scratch, s.local, s.miss, s.groups, s.checkBad, s.linked, s.paired, s.low, s.dots, s.fallback)
			}
		}
		runtime.GC()
	}
}
