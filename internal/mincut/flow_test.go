package mincut

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestAgainstCuts(t *testing.T) {
	rng := rand.New(rand.NewPCG(1021, 20261229))
	for trial := range 700 {
		n := 2 + rng.IntN(9)
		g := New(2)
		for i := 2; i < n; i++ {
			if g.Node() != i {
				t.Fatal(i)
			}
		}
		m := make([]uint64, n*n)
		for range 2 * n * n {
			a, b, w := rng.IntN(n), rng.IntN(n), rng.Uint64N(100)
			g.Add(a, b, w)
			m[a*n+b] += w
		}

		cost := func(mask int) uint64 {
			var z uint64
			for i, x := range m {
				if mask>>(i/n)&1 != 0 && mask>>(i%n)&1 == 0 {
					z += x
				}
			}
			return z
		}
		best := uint64(math.MaxUint64)
		for s := 1; s < 1<<n; s += 4 {
			best = min(best, cost(s))
		}
		var selected int
		for i, z := range g.Cut() {
			if z > 0 {
				selected |= 1 << i
			}
		}
		if selected&3 != 1 || g.Value != best || cost(selected) != best {
			t.Fatal(trial, selected, g.Value, best)
		}
	}
}
