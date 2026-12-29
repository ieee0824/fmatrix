package main

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestCube(t *testing.T) {
	rng := rand.New(rand.NewPCG(252, 8))
	for k := 1; k <= 9; k++ {
		x := make([]int64, 1<<k)
		for i := range x {
			x[i] = int64(rng.Uint64())
		}
		y := slices.Clone(x)
		cube(y)
		for i := range x {
			var z int64
			for j, v := range x {
				z += v << bits.OnesCount(uint(i&^j))
			}
			if z != y[i] {
				t.Fatal(k, i, y[i], z)
			}
		}
	}
	for _, s := range shapes[:5] {
		t.Log(s.run())
	}
}
