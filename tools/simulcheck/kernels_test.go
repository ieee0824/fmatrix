package main

import (
	"slices"
	"testing"

	"fmatrix/internal/single"
)

func TestKernels(t *testing.T) {
	defer single.Start()()
	for _, n := range []int{96, 128} {
		for _, m := range methods(n, 0, false) {
			if v := testing.AllocsPerRun(2, m.Run); v != 0 {
				t.Fatalf("n=%d %s: %g allocations", n, m.Name, v)
			}
		}
	}
}

func TestKernelBoundary(t *testing.T) {
	for _, n := range []int{96, 127, 128} {
		// For every input combination, the same sign is used across
		// the entire inner dimension. The actual decoder is constant-base.
		base := int64(512)
		if n == 128 {
			base = 513
		}
		digits := func(mask int) [3]int64 {
			return [3]int64{int64(mask%3) - 1, int64(mask/3%3) - 1, int64(mask/9) - 1}
		}
		code := func(d [3]int64) int64 { return d[0] + base*d[1] + base*base*base*d[2] }
		for x := range 27 {
			for h := range 27 {
				v := int64(n) * code(digits(x)) * code(digits(h))
				expected := decode3(v, base)
				got := extract(v, n)
				for j := range got {
					if int64(got[j]) != expected[j] || int64(got[j]) != int64(n)*digits(x)[j]*digits(h)[j] {
						t.Fatal(n, x, h, j, expected, got)
					}
				}
			}
		}
	}
}

func TestBitsAndPanSigns(t *testing.T) {
	const n = 128
	ones, minus := make([]int8, n*n), make([]int8, n*n)
	for i := range ones {
		ones[i], minus[i] = 1, -1
	}
	z := make([]int32, n*n)
	for i := range z {
		z[i] = -n
	}
	x, y := make([]int32, n*n), make([]int32, n*n)
	binaryDot(x, split(ones, n), split(minus, n), n)
	if !slices.Equal(x, z) {
		t.Fatal("negative dot")
	}
	preparePan(ones, minus, minus, ones, n).mul(x, y, make([]int32, 2*n), n)
	if !slices.Equal(x, z) || !slices.Equal(y, z) {
		t.Fatal("zero aggregate")
	}
}
