package factorgrid

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Both sides of a repeated pair are represented by separate rules.
func randomGuards(rng *rand.Rand, d, count int) []pairGuard {
	if d < 3 {
		return nil
	}
	g := make([]pairGuard, 0, count)
	for range count {
		i, j := 2+rng.IntN(d-2), 2+rng.IntN(d-2)
		if i > j {
			i, j = j, i
		}
		x := pairGuard{i, j, 1 + rng.IntN(i-1), j}
		if rng.IntN(2) == 0 {
			x = pairGuard{d - j, d - i, d - j, d - x.first}
		}
		g = append(g, x)
	}
	return g
}
func TestMergeLimits(t *testing.T) {
	rng := rand.New(rand.NewPCG(307, 583))
	for trial := range 500 {
		d := 1 + rng.IntN(219)
		g := randomGuards(rng, d, rng.IntN(3*d))
		l, r := make([]int, d), make([]int, d)
		for _, x := range g {
			for k := x.lo; k <= x.hi; k++ {
				if x.first < x.lo {
					l[k] = max(l[k], x.first)
				}
				if x.last > x.hi {
					r[d-k] = max(r[d-k], d-x.last)
				}
			}
		}
		for _, w := range []int{1, 2, 3, bits.Len(uint(d)), 11, 17, bits.UintSize - 1} {
			u := peelLayout(d, w)
			a, b := u.limits(g, false), u.limits(g, true)
			if !slices.Equal(l, a) || !slices.Equal(r, b) {
				t.Fatal(trial, d, w, l, a, r, b)
			}
		}
	}
}
