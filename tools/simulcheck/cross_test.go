package main

import (
	"testing"

	"fmatrix/internal/single"
)

func TestCrossDomain(t *testing.T) {
	check := func(src []int8, m, k int) {
		enc := storeRows(src, m, k)
		a, b := crossEncodings(src, m, k)
		if len(a) != len(enc.five) || len(b) != len(a) {
			t.Fatal("sizes", m, k)
		}
		h := (m + 1) / 2 * k
		dst := make([]float32, h+1)
		for _, f := range []struct {
			read func([]float32, []byte)
			code []byte
		}{{readApart, a}, {readMiddle, b}, {readOne, enc.five}, {readFive, enc.five}} {
			for j := range dst {
				dst[j] = 9000
			}
			f.read(dst[:h], f.code)
			for i := range h {
				v := int(src[i])
				if i+h < len(src) {
					v += 4096 * int(src[i+h])
				}
				if dst[i] != float32(v) {
					t.Fatal(src, m, k, i, dst[i], v)
				}
			}
			if dst[h] != 9000 {
				t.Fatal("overrun", m, k)
			}
		}
	}
	var x [10]int8
	for i := range 59049 {
		v := i
		for j := range x {
			x[j] = int8(v%3 - 1)
			v /= 3
		}
		check(x[:], 2, 5)
	}
	for m := 1; m <= 9; m++ {
		for k := 1; k <= 31; k++ {
			y := make([]int8, m*k)
			for j := range y {
				y[j] = int8((j+j/3)%3 - 1)
			}
			check(y, m, k)
		}
	}
}

func TestCrossProducts(t *testing.T) {
	if single.SGEMM == nil || crossMethods == nil {
		t.Skip("requires SIMD and Accelerate")
	}
	defer single.Start()()
	for _, c := range []rectCase{{"small", 1, 1, 1, 553}, {"partial", 9, 57, 17, 553}, {"boundary", 13, 2047, 7, 553}, {"narrow", 512, 512, 32, 553}} {
		for _, m := range crossMethods(drawRows(c)) {
			if testing.AllocsPerRun(1, m.Run) != 0 {
				t.Fatal(m.Name)
			}
		}
	}
}
