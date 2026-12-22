package main

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestOperators(t *testing.T) {
	methods := []string{"fixed32", "fixed512", "peak32", "peak512", "fit32", "fit512", "peak", "fit", "half", "double"}
	if controls != nil {
		methods = append(methods, "std32", "std512", "explicit")
	}
	rng := rand.New(rand.NewPCG(711, 3456))
	for _, k := range []int{16, 112, 784, 1280} {
		const m = 16
		w := make([]float32, m*k)
		for j := range w {
			w[j] = float32(rng.NormFloat64())
		}
		p := newProblem("test", w, m, k, 23, 4).setup(methods)
		for _, method := range p.methods {
			if testing.AllocsPerRun(2, method.Run) != 0 {
				t.Fatal("allocation", k, method.Name)
			}
			r := p.info[method.Name]
			exp := m*k/2 + len(r.v.plan.Segments)*32
			if method.Name == "explicit" {
				exp += len(r.v.plan.Segments)
			}
			if r.bytes != int64(exp) {
				t.Fatal("bytes", method.Name, r.bytes, exp)
			}
			if len(p.quality(r.v)) != 10 {
				t.Fatal("metadata")
			}
		}
	}
}

func TestPopulation(t *testing.T) {
	const m, k = 8, 16
	w := make([]float32, m*k)
	w[0], w[1] = 1.6, 7
	p := newProblem("test", w, m, k, 453, 3)
	c := p.candidates()["peak512"]
	var base, delta float64
	for i := -128; i < 128; i++ {
		for j := -128; j < 128; j++ {
			a := float64(w[0])*float64(i) + float64(w[1])*float64(j)
			b := 2*float64(i) + 7*float64(j)
			base += a * a
			delta += (a - b) * (a - b)
		}
	}
	if math.Abs(c.relRMS-math.Sqrt(delta/base)) > 1e-12 {
		t.Fatal("non-zero input mean", c.relRMS)
	}
}
