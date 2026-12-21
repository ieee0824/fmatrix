package fixture

import "math/rand/v2"

// Diagonal uses one of eight scaled dense rows per 64 input columns.
// Both inputs are even off the diagonal and odd on it. Their leading
// square minors are identity matrices modulo 2, so each has full rank.
// The diagonal increment is small enough for exact sparse corrections.
func Diagonal(m, k, n int, rng *rand.Rand) ([]float32, []float32) {
	nonzeroEven := func() float32 {
		v := 2 * (1 + rng.IntN(7))
		if rng.IntN(2) != 0 {
			v = -v
		}
		return float32(v)
	}
	book := make([]float32, 8*k)
	for i := range book {
		book[i] = nonzeroEven()
	}
	a, b := make([]float32, m*k), make([]float32, k*n)
	for i := range m {
		for start := 0; start < k; start += 64 {
			id := rng.IntN(8)
			s := [...]float32{-4, -2, -1, 1, 2, 4}[rng.IntN(6)]
			for j := start; j < min(start+64, k); j++ {
				a[i*k+j] = book[id*k+j] * s
			}
		}
		if i < k {
			a[i*k+i]++
		}
	}
	for i := range k {
		for j := range n {
			b[i*n+j] = nonzeroEven()
		}
		if i < n {
			b[i*n+i]++
		}
	}
	return a, b
}
