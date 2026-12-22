package main

import (
	"fmatrix/blockquant"
	"fmatrix/internal/single"
	"math"
	"math/rand/v2"
	"testing"
)

func TestOperators(t *testing.T) {
	defer single.Start()()
	methods := []string{"fixed32", "fixed512", "peak32", "peak512", "fit32", "fit512", "peak", "fit", "half", "double", "match32", "match512", "tight32", "tight512"}
	if controls != nil {
		methods = append(methods, "std32", "std512", "explicit", "best32", "best512", "match32-low64", "tight32-low0", "fit-low131072")
	}
	if single.BLASBatch != nil {
		methods = append(methods, "blas")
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
			exp := 4 * m * k
			if r.v != nil {
				exp = m*k/2 + len(r.v.plan.Segments)*32
			}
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

func TestPreparation(t *testing.T) {
	const m, k = 16, 112
	rng := rand.New(rand.NewPCG(126, 824))
	w := make([]float32, m*k)
	for j := range w {
		w[j] = float32(rng.NormFloat64())
	}
	p := newProblem("test", w, m, k, 122, 2)
	names := []string{"fit", "peak", "match32", "match512", "tight32", "tight512", "read-fit", "read-match32"}
	if conventional != nil {
		names = append(names, "std32", "std512", "best32", "best512")
	}
	for _, solver := range []blockquant.Fit{blockquant.LeastSquares, blockquant.Chord} {
		p.solver = solver
		v := p.candidates()
		for _, name := range names {
			f := p.factory(name, v)
			p.verify(&f)
			if f.alloc == 0 {
				t.Fatal(name)
			}
		}
	}
}

func TestFitCases(t *testing.T) {
	for _, spec := range []string{"normal:193", "uniform:248", "repeat:127"} {
		p := newFitSource(spec, 7829, 11)
		for _, q := range []string{"16", "64", "row", "tree32", "tree512"} {
			a := p.query(q, blockquant.LeastSquares)
			b := p.query(q, blockquant.Chord)
			p.reconstruct(a)
			p.reconstruct(b)
			if math.Abs(a.SquaredError-b.SquaredError) > 1e-12*p.norm {
				t.Fatal(spec, q)
			}
		}
	}
}
