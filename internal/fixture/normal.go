package fixture

import "math/rand/v2"

// Normal fills both operands in row-major order. Round each N(0,1)
// variate to float32 only after sampling, without a shared fixed grid.
func Normal(m, k, n int, rng *rand.Rand) ([]float32, []float32) {
	side := func(size int) []float32 {
		v := make([]float32, size)
		for i := range v {
			v[i] = float32(rng.NormFloat64())
		}
		return v
	}
	return side(m * k), side(k * n)
}
