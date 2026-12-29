package factorgrid

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestFusedLevels(t *testing.T) {
	rng := rand.New(rand.NewPCG(270, 83))
	cases, values := 0, 0
	for k := 1; k <= 18; k++ {
		n := 1 << k
		h := n / 2
		for _, d := range []int64{1, 2, 3, 31, math.MaxInt64} {
			a := make([]int64, n)
			for j := range a {
				a[j] = int64(rng.Uint64())
			}
			b, c := slices.Clone(a), slices.Clone(a)
			overlapParity(a[:h], a[h:], d)
			fusedParity(b[:h], b[h:], d)
			endParity(c[:h], c[h:], d)
			if !slices.Equal(a, b) || !slices.Equal(a, c) {
				t.Fatal(k, d)
			}
			cases++
			values += n
		}
	}
	t.Log("circuits", cases, "values", values)
}
