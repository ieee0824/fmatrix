package main

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestReference(t *testing.T) {
	generatedCases := generated()
	if len(generatedCases) != 268 {
		t.Fatal(len(generatedCases))
	}
	rng := rand.New(rand.NewPCG(302, 52))
	total := 0
	for i := 0; i < 4096; i++ {
		k := 1 + i%9
		mask := uint64(1)<<k - 1
		if i%2 == 0 {
			mask = (mask >> 1) | (uint64(1) << 63)
		}
		bits := func(n int) []uint64 {
			v := make([]uint64, n)
			for i := range v {
				v[i] = rng.Uint64() & mask
			}
			return v
		}
		a, b := bits(1+rng.IntN(9)), bits(1+rng.IntN(11))
		p, q := rng.Uint64()&mask, rng.Uint64()&mask
		for dir := 0; dir < 2; dir++ {
			e := example("mixed", a, b, p, q, k)
			for j := range e.F {
				e.F[j] = int64(rng.Uint64())
			}
			for j := range e.Input {
				e.Input[j] = int64(rng.Uint64())
			}
			want := Dense(e)
			got, _ := Center(e, int64(rng.Uint64()))
			post, _ := Postings(e)
			if !slices.Equal(got, want) || !slices.Equal(post, want) {
				t.Fatal(i, dir, e, got, post, want)
			}
			total += len(want)
			a, b, p, q = b, a, q, p
		}
	}
	t.Log("seeded cases", 8192, "outputs", total)
}
