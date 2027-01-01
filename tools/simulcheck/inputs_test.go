//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/single"
	"testing"
)

func TestLeftSafe(t *testing.T) {
	for _, n := range []int{96, 127, 128} {
		v := make([]int8, n*n)
		for i := range v {
			v[i] = 1
		}
		if leftSafe(v, n) != (n < 128) {
			t.Fatal("full", n)
		}
		for i := range n {
			v[i*n+n-1] = 0
		}
		if !leftSafe(v, n) {
			t.Fatal("last zero", n)
		}
		v[len(v)-1] = -1
		if leftSafe(v, n) != (n < 128) {
			t.Fatal("final row", n)
		}
	}
}

func TestRawProducts(t *testing.T) {
	if single.SGEMM == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, c := range rawCases {
		a, b := c.inputs()
		for _, x := range a.raw {
			if !leftSafe(x, c.n) {
				t.Fatal("unexpected fallback", c)
			}
		}
		// Poison the preconverted right operands, which this study must
		// never use. Verify every result against its source int8 data.
		for _, r := range b {
			for i := range r.fp {
				r.fp[i] = nil
				r.signs[i] = nil
			}
		}
		for _, m := range preparedRaw(a, b, c.n) {
			if k := testing.AllocsPerRun(1, m.Run); k != 0 {
				t.Fatal(c, m.Name, k)
			}
		}
	}
	a, b := inputs(128, 128)
	preparedRaw(a, b, 128)
}
