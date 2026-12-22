package main

import (
	"fmatrix/internal/single"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestTrial(t *testing.T) {
	defer single.Start()()
	names := []string{"prefix", "idx", "idxrows", "bytes", "ans4", "ans8", "balanced", "bidx", "idxword", "bidxword", "bidxrows", "idxlocal", "bidxlocal", "idxshared", "bidxshared", "bans4", "quad", "bquad"}
	if controls != nil {
		names = append(names, "scaled", "qscaled", "split", "bquad2", "bquad1", "scvt")
	}
	if single.BLASBatch != nil {
		names = append(names, "blas")
	}
	for _, shape := range [][3]int{{8, 16, 16}, {24, 1280, 512}, {32, 784, 32}, {40, 4480, 4480}} {
		m, k, g := shape[0], shape[1], shape[2]
		rng := rand.New(rand.NewPCG(444, 812))
		w := make([]float32, m*k)
		for i := range w {
			w[i] = float32(rng.NormFloat64())
			if i/k%2 == 1 && i%5 != 0 {
				w[i] = w[i-k]
			}
		}
		selected := names
		if controls != nil && g == 32 {
			selected = append(slices.Clone(names), "balanced32", "scaled32")
		}
		p := makeInput("test", w, m, k, g, 23, 3).setup(selected)
		if slices.Equal(p.vec(0), p.vec(1)) || p.relativeW <= 0 || p.relativeY <= 0 || p.zeros <= 0 || p.zeros >= 1 || len(p.methods) != len(selected) {
			t.Fatal("fixture")
		}
		for _, f := range p.methods {
			r := p.info[f.Name]
			if f.Name != "blas" && r.mismatches != 0 {
				t.Fatal("wrong result", f.Name)
			}
			if f.Name == "prefix" && (r.left != int64(m*k/2+4*len(p.scales)) || r.sums != p.groups || r.work != 0) {
				t.Fatal("storage")
			}
			if testing.AllocsPerRun(5, f.Run) != 0 {
				t.Fatal("allocation", f.Name)
			}
			p.verify(f.Name, p.count-1, &deviation{})
		}
	}
}

func TestExactAndZero(t *testing.T) {
	const m, k = 8, 48
	for _, v := range []float32{0, 7} {
		w := make([]float32, m*k)
		for i := range w {
			w[i] = v
		}
		p := makeInput("const", w, m, k, 32, 19, 2).setup([]string{"prefix", "idx", "ans4", "ans8", "bytes"})
		if p.relativeW != 0 || p.relativeY != 0 {
			t.Fatal("exact weights")
		}
		for _, r := range p.info {
			if r.abs != 0 || r.scaled != 0 || r.mismatches != 0 {
				t.Fatal("exact product")
			}
		}
	}
}

func TestBadOutput(t *testing.T) {
	p := makeInput("test", make([]float32, 8*16), 8, 16, 16, 78, 1).setup([]string{"prefix"})
	for _, u := range []float32{1, float32(math.NaN()), float32(math.Inf(-1))} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("accepted invalid output")
				}
			}()
			p.dst[4] = u
			p.verify("blas", 0, &deviation{})
		}()
	}
}
