//go:build goexperiment.simd

package main

import (
	"math"
	"testing"

	"fmatrix/internal/depthplan"
	"fmatrix/internal/single"
)

func checkTallWork(t *testing.T, p *wavesPlan, v tallOrder, s tallStats) {
	t.Helper()
	reads, extra := len(v.parts)*p.k*p.l, 0
	if v.retain {
		reads, extra = p.k*p.l, p.k*p.l
	}
	if s.left != p.m*p.k || s.right != reads || s.external != extra || s.calls != depthplan.Calls(v.parts) || s.bands != len(v.parts) || s.adds != s.calls-s.bands || s.peakWords > p.m*p.n || s.peakWords < p.m*p.l {
		t.Fatal(p.roomLayout, v.name, s)
	}
}

func TestTallProducts(t *testing.T) {
	if single.SGEMMAdd == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	checked, repaired := 0, 0
	for ix, c := range [][3]int{{33, 1, 15}, {257, 33, 25}, {319, 683, 35}, {512, 1024, 80}, {513, 2049, 80}, {512, 3072, 80}} {
		m, k, n := c[0], c[1], c[2]
		r := drawTritSource(rectCase{"tall-test", m, k, n, 13007 + uint64(ix)}, 3072)
		for i := range k {
			r.a[i] = 1
			r.a[(m-1)*k+i] = -1
		}
		for i := range r.b[0] {
			r.b[0][i] = 1
			r.b[1][i] = int8(1 - 2*(i/n%2))
			if i/n < k/2 {
				r.b[2][i] = -1
			} else {
				r.b[2][i] = 1
			}
		}
		r.reference()
		p := r.wavesPlan()
		mem := make([]float32, m*n+2)
		mem[0], mem[len(mem)-1] = 23, 42
		w := &rowWork{dst: mem[1 : len(mem)-1 : len(mem)-1]}
		for _, v := range tallOrders(m, k, n) {
			var scratch []float32
			if v.retain {
				scratch = make([]float32, k*p.l)
			}
			for j := range r.b {
				for i := range w.dst {
					w.dst[i] = float32(math.NaN())
				}
				s := p.runTall(w.dst, scratch, j, v)
				checkPartOutput(t, r, w, j, v.name)
				checkTallWork(t, p, v, s)
				if k >= 512 && j == 0 && s.groups < 2*n/5 {
					t.Fatal("overlap repair", c, v.name, s)
				}
				if mem[0] != 23 || mem[len(mem)-1] != 42 {
					t.Fatal("overwrite")
				}
				checked++
				repaired += s.groups
			}
			if ix == 3 {
				if got := testing.AllocsPerRun(2, func() { p.runTall(w.dst, scratch, 3, v) }); got != 0 {
					t.Fatal(v.name, got)
				}
			}
		}
	}
	t.Log("products", checked, "repaired groups", repaired)
}
