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

func TestPowersVector(t *testing.T) {
	// Include all edge combinations, long rows and scalar tails.
	rng := rand.New(rand.NewPCG(5621, 462))
	edges := [...]int{-511, -510, -17, -16, -1, 0, 1, 16, 17, 510, 511}
	n := len(edges)
	h := n*n*n*n*n + 100002
	in := make([]float32, 2*h)
	dst := make([]float32, 5*h)
	want := make([]float32, len(dst))
	for i := range h {
		var x [5]int
		u := i
		for j := range x {
			if i < n*n*n*n*n {
				x[j] = edges[u%n]
				u /= n
			} else {
				x[j] = rng.IntN(1023) - 511
			}
			want[j*h+i] = float32(x[j])
		}
		a, b := encodePowers(x)
		in[i], in[h+i] = float32(a), float32(b)
	}
	for _, mode := range []powersMode{powersFloat, powersShift, powersGuarded} {
		for i := range dst {
			dst[i] = 9999
		}
		switch mode {
		case powersFloat:
			if splitPowers(dst, in, h) {
				t.Fatal("unnecessary check")
			}
		case powersShift:
			splitPowersShift(dst, in, h)
		case powersGuarded:
			for i, v := range in {
				in[i] = v * scaledUnit
			}
			if splitPowersGuarded(dst, in, h) {
				t.Fatal("unexpected overflow")
			}
		}
		for i, v := range dst {
			if v != want[i] {
				t.Fatal(mode, i, v, want[i])
			}
		}
	}
	in[0], in[2*h-1] = float32(math.Inf(1)), float32(math.NaN())
	if !splitPowersGuarded(dst, in, h) || scaledFinite(dst[4*h]) || scaledFinite(dst[5*h-1]) {
		t.Fatal("missing nonfinite")
	}
}

func checkPowers(t *testing.T, r *rowData, p *powersPlan, w *rowWork, j int, mode powersMode, high int) duetStats {
	t.Helper()
	for i := range w.left {
		w.left[i] = 9999
	}
	for i := range w.dst {
		w.dst[i] = 9999
	}
	ok := readPowersLeft(w.left, p.left, p.k)
	if ok != (high <= powersLimit) {
		t.Fatal(high, p.k, ok)
	}
	for i, x := range r.a {
		if w.left[i] != float32(x) {
			t.Fatal("powers left", i)
		}
	}
	b := w.right[:2*p.k*p.h]
	for i := range b {
		b[i] = 9999
	}
	p.rightTable(ok, mode).expandRight(b, p.right[j], p.h)
	s := p.runPowers(j, w.dst, w.left, b, ok, mode)
	for i, v := range r.want[j] {
		if w.dst[i] != float32(v) {
			t.Fatal("powers", r.m, r.k, r.n, j, mode, i, v, w.dst[i], s)
		}
	}
	if ok && s != (duetStats{}) {
		t.Fatal("unexpected correction", s)
	}
	return s
}
func powersPeak(r *rowData) int {
	high := 0
	for row := range r.m {
		n := 0
		for _, x := range r.a[row*r.k:][:r.k] {
			if x != 0 {
				n++
			}
		}
		high = max(high, n)
	}
	return high
}

func TestPowersProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	rng := rand.New(rand.NewPCG(83504, 774))
	pass, fail := 0, 0
	for trial := range 40 {
		m, n := 1+rng.IntN(16), 5*(1+rng.IntN(75))
		k := []int{2, 384, 496, 511, 512, 640, 641, 1024}[trial%8]
		if trial < 8 {
			m = 1
		}
		r := drawRows(rectCase{"powers", m, k, n, uint64(53839 + trial)})
		if trial%3 != 1 {
			for i := range r.a {
				r.a[i] = int8(1 - 2*((i/k)%2))
				if trial%3 == 2 && i%k >= 511 {
					r.a[i] = 0
				}
			}
			for j, b := range r.b {
				for i := range b {
					sign := int8(1 - 2*((i%n+j)%2))
					if j == 1 && i/n >= k/2 {
						sign = -sign
					}
					if j == 2 && i%n >= 2*(n/5) {
						sign = 0
					}
					if j == 3 && i%n < 2*(n/5) {
						sign = 0
					}
					b[i] = sign
				}
			}
			r.reference()
		}
		high := powersPeak(r)
		if high <= powersLimit {
			pass++
		} else {
			fail++
		}
		p, w := r.powersPlan(), r.work(r.m)
		for j := range r.b {
			for mode := powersFloat; mode <= powersGuarded; mode++ {
				checkPowers(t, r, p, w, j, mode, high)
			}
		}
	}
	if min(pass, fail) == 0 {
		t.Fatal(pass, fail)
	}
}

func TestPowersStudyWork(t *testing.T) {
	if os.Getenv("FMATRIX_CHECK_POWERS") != "1" {
		t.Skip("opt-in study")
	}
	if single.BLASSequence == nil {
		t.Fatal("needs Accelerate")
	}
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	fmt.Println("powers-work,case,seed,m,k,n,right,method,left_peak,inspected_bytes,fallback,macs,pair_macs,left_bytes,right_bytes,left_scalars,right_scalars,scratch_scalars,rows,bad,groups,dots")
	for _, tc := range powersCases() {
		r := drawRows(tc)
		high := powersPeak(r)
		p, w := r.powersPlan(), r.work(r.m)
		checkScaledKernel(t, p.m, p.k, 2*p.h)
		for j := range r.b {
			for i, name := range []string{"powers", "shift", "guarded", "duet"} {
				var s duetStats
				checked := 0
				if name == "duet" {
					s = checkDuetAnswer(t, r, p.duetPlan, w, j, false)
				} else {
					s = checkPowers(t, r, p, w, j, powersMode(i), high)
					if p.k > powersLimit {
						checked = len(p.left)
					}
				}
				terms := int64(r.m) * int64(r.k) * int64(r.n)
				fmt.Printf("powers-work,%s,%d,%d,%d,%d,%d,%s,%d,%d,%t,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
					tc.name, tc.seed, r.m, r.k, r.n, j, name, high, checked, high > powersLimit && name != "duet", terms*2/5, terms/2, len(p.left), len(p.right[j]), p.m*p.k, 2*p.h*p.k, len(p.scratch), s.rows, s.bad, s.groups, s.dots)
			}
		}
		runtime.GC()
	}
}
