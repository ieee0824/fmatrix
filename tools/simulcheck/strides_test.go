package main

import (
	"math/rand/v2"
	"testing"

	"fmatrix/internal/single"
)

func TestStoredColumns(t *testing.T) {
	g := rand.New(rand.NewPCG(573, 1))
	for k := 1; k <= 21; k++ {
		for n := 1; n <= 35; n++ {
			b := make([]int8, k*n)
			for i := range b {
				b[i] = int8(g.IntN(3) - 1)
			}
			x := storeColumns(b, k, n)
			h := (n + 1) / 2
			if len(x) != 2*((k*h+4)/5) {
				t.Fatal(k, n, len(x))
			}
			dst := make([]float32, k*h)
			readFive(dst, x)
			for y := range k {
				for i := range h {
					v := int(b[y*n+i])
					if i+h < n {
						v += 4096 * int(b[y*n+i+h])
					}
					if dst[y*h+i] != float32(v) {
						t.Fatal(k, n, y, i, v)
					}
				}
			}
		}
	}
}

func TestStrides(t *testing.T) {
	if stridesMethods == nil {
		t.Skip("needs Accelerate and SIMD")
	}
	defer single.Start()()
	for _, c := range []rectCase{
		{"tiny", 1, 1, 1, 0}, {"odd", 19, 157, 127, 1}, {"even", 192, 512, 64, 2}, {"tall", 17, 2047, 5, 3}, {"boundary", 3, 101, 1001, 4},
	} {
		for _, m := range stridesMethods(drawRows(c)) {
			if testing.AllocsPerRun(1, m.Run) != 0 {
				t.Fatal(c, m.Name)
			}
			if m.Batch != nil {
				m.Batch(3)
			}
		}
	}
}
