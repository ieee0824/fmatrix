//go:build goexperiment.simd

package main

import (
	"math"
	"math/rand/v2"
	"testing"

	"fmatrix/internal/single"
)

func TestSidonProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	var alerts, loss, reject int
	codes := []sidonCode{sidonWeights(), cubicWeights()}
	for test, k := range []int{1, 408, 512, 768, 896, 1024, 1088, 1152} {
		lanes := []int{1, 16, 17, 32, 16, 19, 16, 17}[test]
		r := drawRows(rectCase{"test", 4, k, 132 * lanes, uint64(606 + test)})
		// True x=408 can resemble x=0,w=1. Also test a pure w carry,
		// a coherent high part, cancellation, and an independent right.
		for l := range k {
			r.a[l] = 1
			for j := range r.n {
				v := l*r.n + j
				r.b[0][v] = 1
				r.b[1][v] = int8(1 - 2*(2*l/k))
				r.b[2][v] = 0
				if j < r.n/3 && l < 408 || j >= r.n/3 && j < 2*r.n/3 && l < 409 {
					r.b[2][v] = 1
				}
			}
		}
		r.reference()
		w, m := r.partWork(), r.supports()
		for j := range r.b {
			for _, c := range codes {
				p := r.sidonPlan(j, m, c, 44)
				s := p.run(w, j, false)
				checkPartOutput(t, r, w, j, "sidon")
				for i := range w.dst {
					w.dst[i] = float32(math.NaN())
				}
				all := p.run(w, j, true)
				checkPartOutput(t, r, w, j, "full")
				if s.alerts != all.alerts || s.dots > all.dots {
					t.Fatal("selective", s, all)
				}
				alerts += s.alerts
				loss += s.badMain
				reject += s.alerts - s.recovered
			}
			e := r.elevenPlan(j, m)
			stats := e.run(w, j)
			checkPartOutput(t, r, w, j, "eleven")
			alerts += stats.alerts
		}
	}
	if min(alerts, loss, reject) == 0 {
		t.Fatal(alerts, loss, reject)
	}
}

func TestSidonAllPositions(t *testing.T) {
	const h = 47 * 17
	r := drawRows(rectCase{"test", 1, 64, 3 * h, 101})
	m := r.supports()
	w := r.partWork()
	p := r.sidonPlan(0, m, cubicWeights(), 47)
	raw := make([]float32, p.width)
	limits := p.radii[m.weight[0]*p.q:][:p.q]
	for _, j := range []int{0, 5, 16, 17, 47, p.h - 1, h, h + 4, p.width - 1} {
		for _, x := range []float32{float32(math.NaN()), float32(math.Inf(-1)), float32(math.Inf(1)), scaledUnit} {
			raw[j] = x
			if !splitSidonCubic(p, w.dst, raw, limits) {
				t.Fatal("bad index", j, x)
			}
			for lane, d := range p.delta {
				if (d != 0) != (lane == j%p.q) {
					t.Fatal("contamination", lane, j, d)
				}
			}
			raw[j] = 0
		}
	}
}

func TestElevenRead(t *testing.T) {
	rng := rand.New(rand.NewPCG(7162, 929))
	var okCount, failCount int
	for trial := range 100000 {
		n := rng.IntN(1153)
		var x [11]int
		for j := range x {
			b := n
			if j < 4 || trial%2 == 0 && j < 7 {
				b = min(b, 100)
			}
			x[j] = rng.IntN(2*b+1) - b
		}
		z := elevenEncode(x)
		y, ok := elevenRead(z, n)
		if ok {
			okCount++
			if x != y {
				t.Fatal(n, x, y, z)
			}
		} else {
			failCount++
		}
	}
	if min(okCount, failCount) == 0 {
		t.Fatal(okCount, failCount)
	}
}
