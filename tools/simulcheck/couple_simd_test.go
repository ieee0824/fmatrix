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

func TestCoupleHorner(t *testing.T) {
	// Cover ragged and very short groups, including a nonfinite
	// observation that can never match a finite integer.
	for h := 1; h < 500; h++ {
		for _, k := range []int{768, 1024} {
			v := coupleChoice(k, false)
			span := v.checkWidth(h)
			y, aux := make([]float32, h), make([]float32, span)
			for i := range y {
				y[i] = float32(i%19 - 9)
				aux[i%span] = float32(v.m)*aux[i%span] + y[i]*scaledUnit
			}
			if coupleMismatch(y, aux, v.m) {
				t.Fatal(h, v)
			}
			for _, i := range []int{0, h / 2, h - 1} {
				y[i]++
				if !coupleMismatch(y, aux, v.m) {
					t.Fatal("missed", h, v, i)
				}
				y[i]--
			}
			aux[span-1] = float32(math.NaN())
			if !coupleMismatch(y, aux, v.m) {
				t.Fatal("NaN", h)
			}
		}
	}
}

// Check the exact integer identities of accepted provisional digits,
// including biased estimates at the half-integer and overflow edges.
func TestCoupleVectors(t *testing.T) {
	rng := rand.New(rand.NewPCG(600, 240))
	verified, invalid := 0, 0
	for _, k := range []int{384, 512, 640, 768, 1024} {
		for _, extra := range []bool{false, true} {
			const h = 137
			p := &couplePlan{v: coupleChoice(k, extra), h: h, good: make([]int32, h)}
			x, y, z := make([]float32, 3*h), make([]float32, 3*h), make([]float32, 2*h)
			for trial := range 256 {
				for i := range z {
					r := rng.IntN(1<<25-1) - (1<<24 - 1)
					if trial%4 == 0 {
						r = rng.IntN(1<<21) - (1 << 20)
					}
					if trial%4 == 1 {
						r = (1 - 2*(i%2)) * (1<<24 - 1 - rng.IntN(129))
					}
					z[i] = float32(r) * scaledUnit
				}
				z[0] = float32(math.Inf(1))
				z[h+1] = float32(math.Inf(-1))
				z[2] = float32(math.NaN())
				wx, wy := rng.IntN(p.v.a), rng.IntN(p.v.a)
				decoders := []func(*couplePlan, []float32, []float32, []float32, int, int) bool{splitCoupleMax, splitCoupleOne, splitCoupleSquare}
				if p.v.t == 1 {
					decoders = []func(*couplePlan, []float32, []float32, []float32, int, int) bool{splitCoupleMaxUnit, splitCoupleOneUnit, splitCoupleSquareUnit}
				}
				for which, fn := range decoders {
					if !fn(p, x, y, z, wx, wy) {
						t.Fatal("no alert")
					}
					for j, ok := range p.good {
						if ok == 0 {
							invalid++
							continue
						}
						if j < 3 {
							t.Fatal("nonfinite accepted")
						}
						var digits [6]int
						for i := range 3 {
							digits[i], digits[i+3] = int(x[i*h+j]), int(y[i*h+j])
							if float32(digits[i]) != x[i*h+j] || float32(digits[i+3]) != y[i*h+j] {
								t.Fatal("fractional")
							}
						}
						a, b := p.v.words(digits)
						if float32(a)*scaledUnit != z[j] || float32(b)*scaledUnit != z[h+j] || !p.v.certify(digits, wx, wy, which == 2) {
							t.Fatal(k, extra, which, j, z[j]*scaledBack, z[h+j]*scaledBack, digits, a, b, wx, wy)
						}
						verified++
					}
				}
			}
		}
	}
	if verified == 0 || invalid == 0 {
		t.Fatal(verified, invalid)
	}
	t.Log("provisional identities", verified, invalid)
}

func TestCoupleProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	var overflow, linked, fallback, repairs int
	for trial, k := range []int{1, 384, 448, 512, 513, 640, 768, 800, 1024} {
		r := drawRows(rectCase{"trial", 6, k, 3 * (27 + trial*8), uint64(600 + trial)})
		for j := range r.b[0] {
			r.b[0][j] = 1
			if (j/r.n)%2 == 0 {
				r.b[1][j] = 1
			} else {
				r.b[1][j] = -1
			}
		}
		for _, extra := range []bool{false, true} {
			v := coupleChoice(k, extra)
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
				p := r.couplePlan(extra)
				for j := range r.b {
					for _, mode := range []coupleMode{coupleNormal, coupleOne, coupleSquare, coupleWhole} {
						for i := range w.dst {
							w.dst[i] = 9999
						}
						s := p.run(w, j, mode)
						checkPartOutput(t, r, w, j, "coupled")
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
	if fallback == 0 || repairs == 0 || overflow == 0 {
		t.Fatal(fallback, repairs, overflow)
	}
	t.Log("fallback, direct paired, nonfinite, linked", fallback, repairs, overflow, linked)
}

// A local range test alone does not rule out a whole digit slipping
// into y1. The shifted value must be caught by the shared observation.
func TestCoupleAmbiguous(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, k := range []int{768, 1024} {
		v := coupleChoice(k, false)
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
		w, p := r.partWork(), r.couplePlan(false)
		s := p.run(w, 0, coupleNormal)
		if s.local != 0 || s.groups != p.span || s.linked != p.h || s.paired != p.h || s.low != 0 {
			t.Fatal(k, s, p.h, p.span)
		}
		checkPartOutput(t, r, w, 0, "linked")
	}
}

func TestCoupleStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_COUPLE") != "1" {
		t.Skip("opt-in study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	fmt.Println("couple-work,case,seed,m,k,n,right,method,a,b,t,period,span,peak,main_macs,check_macs,extra_macs,left_scalars,right_scalars,backup_bytes,scratch_bytes,local,miss,groups,check_bad,linked,paired,low,dots,fallback")
	shapes := map[[3]int]bool{}
	for _, tc := range coupleCases() {
		r := drawRows(tc)
		w := r.partWork()
		a, b := r.couplePlan(false), r.couplePlan(true)
		for _, width := range []int{2 * a.h, a.span, b.span} {
			key := [3]int{a.rows, a.k, width}
			if width > 0 && !shapes[key] {
				checkScaledKernel(t, a.rows, a.k, width)
				shapes[key] = true
			}
		}
		for j := range r.b {
			for i, name := range []string{"couple", "square", "one", "whole", "extra"} {
				p := a
				if i == 4 {
					p = b
				}
				mode := []coupleMode{coupleNormal, coupleSquare, coupleOne, coupleWhole, coupleNormal}[i]
				for i := range w.dst {
					w.dst[i] = 9999
				}
				s := p.run(w, j, mode)
				checkPartOutput(t, r, w, j, name)
				raw := int64(p.rows) * int64(r.k)
				main, aux := raw*int64(2*p.h), raw*int64(p.span)
				left := len(p.pairs)
				if p.span > 0 {
					left += p.rows * p.k
				}
				if s.fallback {
					main = raw * int64(2*r.n)
					aux = 0
				}
				extra := int64(s.dots) * int64(r.k)
				scratch := 4 * (len(p.scratch) + len(p.check) + len(p.good))
				fmt.Printf("couple-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%t\n",
					tc.name, tc.seed, r.m, r.k, r.n, j, name, p.v.a, p.v.b, p.v.t, p.v.g, p.span, p.peak, main, aux, extra, left,
					len(p.packed[j])+len(p.aux[j]), len(p.codes[j]), scratch, s.local, s.miss, s.groups, s.checkBad, s.linked, s.paired, s.low, s.dots, s.fallback)
			}
		}
		runtime.GC()
	}
}
