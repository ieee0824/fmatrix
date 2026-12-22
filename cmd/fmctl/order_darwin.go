package main

import (
	"flag"
	"fmt"
	"math"
)

var verifyOrder = flag.Bool("verify-ordered", false, "diagnostic: require bitwise sequential FP32, report failures of the 2e-5 FP64 error gate separately (-verify-log)")

// verifySequential is a diagnostic for long dot products. Do not use it to
// certify the original FP64 error limit. Always reject a single bit change
// relative to explicitly rounded, left-to-right FP32 multiplication and sum.
func verifySequential(r []byte, a, b []float32, m, k, n int) (comparison, int, error) {
	var c comparison
	if min(m, k, n) < 1 || max(m, k, n) > 8192 || len(a) != m*k || len(b) != k*n || len(r) != 16+4*m*n {
		return c, 0, fmt.Errorf("invalid order diagnostic dimensions")
	}
	count := 0
	for i := range m {
		for first := 0; first < n; first += 96 {
			w := min(96, n-first)
			var sum, norm [96]float64
			var fp [96]float32
			for l, v := range a[i*k : i*k+k] {
				for q, u := range b[l*n+first : l*n+first+w] {
					fp[q] = float32(fp[q] + float32(v*u))
					d := float64(v) * float64(u)
					sum[q] += d
					norm[q] += math.Abs(d)
				}
			}
			for q, x := range fp[:w] {
				bits := math.Float32bits(x)
				if bits&0x7f800000 == 0x7f800000 || word(r, 4+i*n+first+q) != bits {
					return c, count, fmt.Errorf("not sequential FP32 at (%d,%d)", i, first+q)
				}
				e := math.Abs(sum[q]-float64(x)) / max(1e-30, norm[q])
				if !(e <= 2e-5) {
					count++
				}
				if float32(sum[q]) != x {
					c.different++
				}
				c.worst = max(c.worst, e)
			}
		}
	}
	return c, count, nil
}
