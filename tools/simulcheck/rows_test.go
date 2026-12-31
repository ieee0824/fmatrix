//go:build goexperiment.simd

package main

import (
	"testing"

	"fmatrix/internal/single"
)

func TestAllRowDigits(t *testing.T) {
	const k = 2047
	lo, hi := make([]float32, 2*k+1), make([]float32, 2*k+1)
	for high := -k; high <= k; high++ {
		for j := range hi {
			hi[j] = float32(high*4096 + j - k)
		}
		twoRows(lo, hi)
		for j := range hi {
			if lo[j] != float32(j-k) || hi[j] != float32(high) {
				t.Fatal(j, high, lo[j], hi[j])
			}
		}
	}
}

func TestSingleProductRows(t *testing.T) {
	if single.SGEMM == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, c := range []rectCase{
		{"tiny", 1, 1, 1, 43}, {"odd", 85, 173, 99, 41}, {"even", 128, 128, 128, 553},
		{"last", 17, 2047, 9, 779}, {"thin", 2, 2047, 1, 55},
	} {
		r := drawRows(c)
		for _, m := range makeRows(r) {
			if testing.AllocsPerRun(1, m.Run) != 0 {
				t.Fatal(c, m.Name)
			}
		}
		for j := range r.a {
			r.a[j] = 1 - 2*int8((j/r.k)%2)
		}
		for i, b := range r.b {
			for j := range b {
				b[j] = 1 - 2*int8((j%r.n+i)%2)
			}
		}
		r.reference()
		makeRows(r)
	}
}

func TestSingleProductLimit(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("K=2048 is ambiguous at the midpoint")
		}
	}()
	pairRows(make([]float32, 2048), make([]int8, 4096), 2, 2048)
}
