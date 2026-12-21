//go:build !purego

package fmatrix

import (
	"math"
	"math/rand/v2"
	"testing"

	"golang.org/x/sys/cpu"
)

func TestByteTileARM64(t *testing.T) {
	if !cpu.ARM64.HasASIMDDP {
		t.Skip("SDOT not detected")
	}
	rng := rand.New(rand.NewPCG(177, 194))
	for _, k := range []int{1, 2, 3, 4, 5, 7, 8, 9, 12, 13, 15, 16, 32, 65, 77, 127, 513, 8192} {
		m, n := 17, 19
		a, b := make([]float32, m*k), make([]float32, k*n)
		for i := range a {
			a[i] = float32(math.Ldexp(float64(rng.IntN(256)-128), i/k-8))
		}
		for j := range b {
			b[j] = float32(math.Ldexp(float64(rng.IntN(256)-128), 9-j%n))
		}
		checkPair(t, a, b, m, k, n)
	}
	// Products near the int32 limit, with positive and negative results.
	const k = 8192
	a, b := make([]float32, 8*k), make([]float32, k*8)
	for i := range a {
		a[i] = -128
		b[i] = 127
		if i%2 == 0 {
			b[i] = -128
		}
	}
	a[0], b[0] = 1, 3
	checkPair(t, a, b, 8, k, 8)
}
