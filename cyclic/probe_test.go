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

func TestOrderedControl(t *testing.T) {
	rng := rand.New(rand.NewPCG(59182, 73121))
	for k := 2; k <= 180; k++ {
		// Use positions at both sides of every possible wrap point.
		x := randomPattern(rng, k, 16)
		x.Step = 1
		y := randomPattern(rng, k, 13)
		for _, s := range []int32{-1, 1} {
			cols := make([]Pattern, k)
			for j := range cols {
				cols[j] = Pattern{Step: s, Offset: int32(j), Runs: y.Runs}
			}
			p := patternPlan(t, k, []Pattern{x}, cols)
			a, b := make([]int64, k), make([]int64, k)
			if p.Mul(a) != nil || p.MulRectangles(b) != nil {
				t.Fatal(k, s)
			}
			for i, v := range a {
				if v != b[i] {
					t.Fatal(k, s, i, v, b[i])
				}
			}
		}
	}
}
