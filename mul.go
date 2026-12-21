// Package fmatrix multiplies contiguous row-major float32 matrices.
//
//go:generate go run ./internal/gen
package fmatrix

// Mul overwrites C (m by n) with A (m by k) times B (k by n).
// C must not overlap A or B. The slice lengths must match exactly.
func Mul(c, a, b []float32, m, k, n int) {
	check(c, a, b, m, k, n)
	if m == 0 || n == 0 {
		return
	}
	if k == 0 {
		clear(c)
		return
	}
	product(c, a, b, m, k, n, auto)
}
func shape(x []float32, r, s int) bool {
	return r >= 0 && s >= 0 && (r == 0 && len(x) == 0 || r > 0 && len(x)/r == s && len(x)%r == 0)
}
func check(c, a, b []float32, m, k, n int) {
	if !shape(c, m, n) || !shape(a, m, k) || !shape(b, k, n) {
		panic("fmatrix: invalid shape")
	}
}

type policy int

const (
	auto policy = iota
	fixed
	packed
	direct
)

// Blocked is a portable i-k-j reference implementation.
func Blocked(c, a, b []float32, m, k, n int) {
	check(c, a, b, m, k, n)
	clear(c)
	if len(c) == 0 || k == 0 {
		return
	}
	for p := 0; p < k; p += 64 {
		for i := 0; i < m; i++ {
			row := c[i*n : (i+1)*n]
			for l := p; l < min(k, p+64); l++ {
				v := a[i*k+l]
				for j, x := range b[l*n : (l+1)*n] {
					row[j] += v * x
				}
			}
		}
	}
}
