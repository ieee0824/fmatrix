package fmatrix

// Fixed uses greedy 16-column strips without packing (benchmark control).
func Fixed(c, a, b []float32, m, k, n int) { variant(c, a, b, m, k, n, fixed) }

// Packed uses greedy 16-column strips, always packing B.
func Packed(c, a, b []float32, m, k, n int) { variant(c, a, b, m, k, n, packed) }

// Direct uses the mixed tile planner without packing.
func Direct(c, a, b []float32, m, k, n int) { variant(c, a, b, m, k, n, direct) }
func variant(c, a, b []float32, m, k, n int, v policy) {
	check(c, a, b, m, k, n)
	if len(c) == 0 || k == 0 {
		clear(c)
		return
	}
	product(c, a, b, m, k, n, v)
}
