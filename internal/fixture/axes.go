// Package fixture supplies identical matrix inputs to the host and board tools.
package fixture

import (
	"math"
	"math/rand/v2"
)

// Axes builds a pair with three sets of independent power-of-two scales.
// Both integer matrices have an odd diagonal and even off-diagonal
// entries. Their leading square minors have odd determinants. The
// subsequent diagonal scaling is invertible. No template rows are used.
func Axes(m, k, n int, rng *rand.Rand) ([]float32, []float32) {
	e := make([]int, m+k+n)
	for i := range e {
		e[i] = rng.IntN(17) - 8
		if i >= m && i < m+k {
			e[i] = rng.IntN(41) - 20
		}
	}
	side := func(rows, cols int, left, right []int) []float32 {
		x := make([]float32, rows*cols)
		for i := range rows {
			for j := range cols {
				v := 2 * (rng.IntN(128) - 64)
				if i == j {
					v++
				}
				x[i*cols+j] = float32(math.Ldexp(float64(v), left[i]-right[j]))
			}
		}
		return x
	}
	return side(m, k, e[:m], e[m:m+k]), side(k, n, e[m:m+k], e[m+k:])
}
