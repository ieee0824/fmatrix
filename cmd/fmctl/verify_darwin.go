package main

import (
	"fmt"
	"math"
)

// Verify each output against an independent FP64 dot product. Visit
// a contiguous strip of B at a time. The order of terms within each
// dot product is identical to the scalar i,j,l reference.
func verify(r []byte, a, b []float32, m, k, n int) (float64, error) {
	v, err := verifyAll(r, a, b, m, k, n)
	return v.worst, err
}

type comparison struct {
	worst     float64
	different int
}

// Optional check for very large integer file products. A non-match or
// an ineligible input takes the full per-element reference path below.
// Timed device work has already completed when this function is called.
var exactDoubleProduct func([]byte, problem) bool

func verifyFileProduct(reply []byte, x problem) (comparison, string, error) {
	if exactDoubleProduct != nil && x.m*x.k*x.n >= 1<<28 && exactDoubleProduct(reply, x) {
		return comparison{}, "accelerate-fp64-exact", nil
	}
	v, err := verifyAll(reply, x.a, x.b, x.m, x.k, x.n)
	return v, "go-fp64", err
}

func (v comparison) checkRounding(mode uint32) error {
	// Integer kernels accumulate exact int32 dot products. The dyadic
	// result and its FP64 reference are exact before the final FP32 rounding.
	switch mode {
	case 7, 15, 21, 22, 26, 27, 29, 30, 31, 32, 33, 34, 52:
		if v.different != 0 {
			return fmt.Errorf("%d integer-kernel results differ from the once-rounded reference", v.different)
		}
	}
	return nil
}

func verifyAll(r []byte, a, b []float32, m, k, n int) (comparison, error) {
	var check comparison
	if len(r) != 16+4*m*n {
		return check, fmt.Errorf("bad result length")
	}
	checked := stage("checked rows", m)
	const width = 128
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
					return check, fmt.Errorf("wrong product at %d,%d: %g vs %g", i, col+j, x, sum)
				}
				if float32(sum) != float32(x) {
					check.different++
				}
				check.worst = max(check.worst, e)
			}
		}
		checked.advance(i + 1)
	}
	return check, nil
}
