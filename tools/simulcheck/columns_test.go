//go:build goexperiment.simd

package main

import (
	"math/rand/v2"
	"testing"

	"fmatrix/internal/single"
)

func TestColumnAliases(t *testing.T) {
	g := rand.New(rand.NewPCG(569, 12))
	for _, m := range []int{1, 2, 3, 7, 17} {
		for n := 1; n <= 519; n++ {
			x := make([]float32, m*n)
			for i := range x {
				x[i] = float32(g.IntN(4095) - 2047)
			}
			f := axisFold(x, m, n)
			a := make([]float32, len(x)+2)
			a[0], a[len(a)-1] = 9876, 5432
			copy(a[1:], f)
			unfoldColumns(a[1:len(a)-1], m, n)
			for j, y := range x {
				if a[1+j] != y {
					t.Fatal(m, n, j, a[1+j], y)
				}
			}
			if a[0] != 9876 || a[len(a)-1] != 5432 {
				t.Fatal("overrun", m, n)
			}
		}
	}
}

func TestColumnProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, c := range []rectCase{
		{"unit", 1, 1, 1, 0}, {"odd", 31, 2047, 129, 9}, {"short", 192, 512, 64, 21},
		{"even", 256, 256, 256, 553}, {"tall", 17, 95, 1, 1}, {"narrow", 2, 2047, 513, 2},
	} {
		r := drawRows(c)
		for _, q := range makeColumns(r) {
			if testing.AllocsPerRun(1, q.Run) != 0 {
				t.Fatal(c, q.Name)
			}
		}
	}
}
