//go:build armprobe

package cyclic

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestTwoSums(t *testing.T) {
	rng := rand.New(rand.NewPCG(48815, 57719))
	for trial := range 100000 {
		m := uint32(math.MaxInt32)
		if trial%2 != 0 {
			m = 1 + rng.Uint32N(m)
		}
		n, a, b, w := rng.Uint32N(m+1), rng.Uint32N(m), rng.Uint32N(m), rng.Uint32N(m+1)
		if got, want := twoSums(n, m, a, b, w), byFloors(n, m, a, b, w); got != want {
			t.Fatal(n, m, a, b, w, got, want)
		}
	}
}
