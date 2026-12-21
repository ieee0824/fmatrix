package fmatrix

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestShapes(t *testing.T) {
	rng := rand.New(rand.NewPCG(31, 13))
	for z := 0; z < 2400; z++ {
		m, k, n := rng.IntN(77), rng.IntN(19), rng.IntN(135)
		if z < 60 {
			m, k, n = 49+rng.IntN(14), 255+rng.IntN(270), 125+rng.IntN(40)
		}
		a, b, c := make([]float32, m*k), make([]float32, k*n), make([]float32, m*n)
		for _, v := range [][]float32{a, b} {
			for j := range v {
				v[j] = float32(rng.IntN(9) - 4)
			}
		}
		want := make([]float32, len(c))
		Blocked(want, a, b, m, k, n)
		for _, mode := range []policy{auto, fixed, packed, direct} {
			for i := range c {
				c[i] = 99
			}
			if mode == auto {
				Mul(c, a, b, m, k, n)
			} else if m*k*n > 0 {
				product(c, a, b, m, k, n, mode)
			} else {
				continue
			}
			if !slices.Equal(c, want) {
				t.Fatalf("shape %d %d %d mode %v", m, k, n, mode)
			}
		}
	}
}
