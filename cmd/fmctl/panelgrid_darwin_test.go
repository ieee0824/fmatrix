package main

import (
	"math/rand/v2"
	"testing"
)

func TestPanelGridExhaustive(t *testing.T) {
	r := rand.New(rand.NewPCG(123, 567))
	for trial := range 1200 {
		m, k, n := 1+r.IntN(34), 1+r.IntN(47), 1+r.IntN(45)
		maxH, maxW := 1+r.IntN(m), 1+r.IntN(n)
		budget := r.IntN(24 + 4*((maxH+maxW+8)*(k+1)+maxH*maxW))
		for _, keep := range []bool{true, false} {
			x, y, err := fitPanelGrid(m, k, n, maxH, maxW, budget, keep)
			peak := 0
			var best int64
			for h := 1; h <= maxH; h++ {
				for w := 1; w <= maxW; w++ {
					var size int64
					cur := 0
					for i := 0; i < m; i += h {
						for j := 0; j < n; j += w {
							height, width := min(h, m-i), min(w, n-j)
							a, b := 4*((k+1)/2)*2*((height+3)/4)*4, 4*((k+1)/2)*2*((width+3)/4)*4
							cur = max(cur, 24+a+b+4*height*width)
							size += int64(24 + b)
							if !keep || j == 0 {
								size += int64(a)
							}
						}
					}
					if size != panelGridCost(m, k, n, h, w, keep) {
						t.Fatal("edge cost", trial)
					}
					if cur <= budget && (best == 0 || size < best || size == best && cur < peak) {
						peak, best = cur, size
					}
				}
			}
			if (err != nil) != (best == 0) {
				t.Fatal(trial, err, best)
			}
			if err == nil {
				_, got := panelSizes(x, k, y)
				if x > maxH || y > maxW || panelGridCost(m, k, n, x, y, keep) != best || peak != got {
					t.Fatal(m, k, n, maxH, maxW, budget, keep, x, y, best, peak, got)
				}
			}
		}
	}
}

func TestPanelGridMegabyte(t *testing.T) {
	h, w, err := fitPanelGrid(512, 512, 512, 512, 512, 1<<20, true)
	if err != nil || h != 256 || w != 128 || panelGridCost(512, 512, 512, h, w, true) != (3<<20)+8*24 {
		t.Fatal(h, w, err)
	}
	for _, budget := range []int{1 << 20, 40 << 20, 193 << 20} {
		h, w, err := fitPanelGrid(8192, 8192, 8192, 8192, 8192, budget, true)
		req, peak := panelSizes(h, 8192, w)
		if err != nil || req > 129<<20 || peak > budget || h*w > 1<<24 || h*w*8192 > 1<<36 {
			t.Fatal(h, w, budget, err)
		}
	}
}
