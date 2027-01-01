//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/single"
	"testing"
)

func TestPanelRows(t *testing.T) {
	for _, z := range [][3]int{{1, 1, 1}, {16, 16384, 8}, {256, 256, 128}, {384, 384, 64}, {512, 512, 64}, {1024, 1024, 32}, {2047, 2047, 32}} {
		if panelRows(z[0], z[1]) != z[2] {
			t.Fatal(z)
		}
	}
}

func TestTileProducts(t *testing.T) {
	if single.SGEMM == nil {
		t.Skip("requires Accelerate")
	}
	defer single.Start()()
	for _, c := range []rectCase{
		{"tiny", 1, 7, 1, 743}, {"odd", 257, 65, 321, 101}, {"padded", 129, 67, 559, 101},
		{"even", 256, 256, 256, 553}, {"narrow", 37, 2047, 5, 101},
	} {
		r := drawRows(c)
		for _, v := range makeTiles(r) {
			if testing.AllocsPerRun(1, v.Run) != 0 {
				t.Fatal(c, v.Name)
			}
		}
		w := r.work(2 * ((r.m + 1) / 2))
		for _, chunk := range []int{1, 3, 17, 32, 64, 199} {
			scratch := make([]float32, chunk*c.k)
			r.verify("boundary", w.dst, func(j int) { r.tiled2(w.dst, scratch, w.b[j], chunk, true) })
		}
	}
}
