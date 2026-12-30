package rowtrie

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

func TestRangeMax(t *testing.T) {
	var r maxima
	rng := rand.New(rand.NewPCG(80, 19))
	const w = bits.UintSize
	for _, n := range []int{1, 2, w - 1, w, w + 1, 2*w - 1, 2 * w, 2*w + 1, 5*w + 3, 11*w + 1} {
		a := make([]int, n)
		for run := range 4 {
			for i := range a {
				switch run {
				case 0:
					a[i] = rng.IntN(41) - 20
				case 1:
					a[i] = i
				case 2:
					a[i] = n - i
				case 3:
					a[i] = -7
				}
			}
			r.build(a)
			for i := range a {
				m := a[i]
				for j := i; j < n; j++ {
					m = max(m, a[j])
					if got := r.get(i, j); got != m {
						t.Fatalf("max %d [%d,%d]: %d, want %d", n, i, j, got, m)
					}
				}
			}
		}
	}
}
