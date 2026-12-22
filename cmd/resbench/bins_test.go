package main

import (
	"fmatrix/internal/fixture"
	"math/rand/v2"
	"testing"
)

func TestBinAgreement(t *testing.T) {
	rng := rand.New(rand.NewPCG(2176, 94134))
	for _, k := range []int{1, 37, 64, 65, 127, 128, 129, 512, 1899} {
		for _, size := range []int{1, 2, 7, 24} {
			const m, n = 17, 29
			w := &fixture.Windows{Earlier: make([]int, size*m), Later: make([]int, size*n), K: k}
			for _, d := range [][]int{w.Earlier, w.Later} {
				for i := range d {
					d[i] = rng.IntN(k)
				}
			}
			p := problem{m: m, k: k, n: n, c: make([]float32, m*n), integer: true}
			p.expandBins(w)
			ref := p.reference()
			for i, want := range ref.events {
				var z float32
				for t := range k {
					z += p.a[i/n*k+t] * p.b[t*n+i%n]
				}
				if z != want {
					t.Fatal(k, size, i, z, want)
				}
			}
			e := experiment{problem: p, ref: ref, stats: make(map[string]info), names: []string{"sets", "sets-first", "signs"}}
			e.setup(0, 0)
			if len(e.stats) != 3 {
				t.Fatal("missing baseline")
			}
		}
	}
}
