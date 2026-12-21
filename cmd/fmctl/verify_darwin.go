package main

import (
	"fmt"
	"math"
)

// Verify each output against an independent FP64 dot product. Visit
// a contiguous strip of B at a time. The order of terms within each
// dot product is identical to the scalar i,j,l reference.
func verify(r []byte, a, b []float32, m, k, n int) (float64, error) {
	if len(r) != 16+4*m*n {
		return 0, fmt.Errorf("bad result length")
	}
	const width = 128
	worst := 0.
	for i := range m {
		for col := 0; col < n; col += width {
			w := min(width, n-col)
			var sums, norms [width]float64
			for l, y := range a[i*k : (i+1)*k] {
				p := l*n + col
				for j, z := range b[p : p+w] {
					v := float64(y) * float64(z)
					sums[j] += v
					norms[j] += math.Abs(v)
				}
			}
			for j, sum := range sums[:w] {
				x := float64(math.Float32frombits(word(r, 4+i*n+col+j)))
				e := math.Abs(sum-x) / max(1e-30, norms[j])
				if !(e <= 2e-5) {
					return 0, fmt.Errorf("wrong product at %d,%d: %g vs %g", i, col+j, x, sum)
				}
				worst = max(worst, e)
			}
		}
	}
	return worst, nil
}
