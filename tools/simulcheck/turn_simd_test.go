//go:build goexperiment.simd

package main

import (
	"math"
	"testing"

	"fmatrix/internal/single"
)

func TestTurnProducts(t *testing.T) {
	if single.SGEMMAdd == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	checked, repaired := 0, 0
	for ix, c := range [][3]int{{33, 1, 15}, {257, 33, 25}, {319, 683, 35}, {512, 1024, 80}, {513, 2049, 80}, {512, 3072, 80}} {
		m, k, n := c[0], c[1], c[2]
		r := drawTritSource(rectCase{"turn-test", m, k, n, 151007 + uint64(ix)}, 3072)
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
		for _, v := range turnOrders(m, k, n) {
			for j := range r.b {
				for i := range w.dst {
					w.dst[i] = float32(math.NaN())
				}
				s := p.runTurn(w.dst, j, v)
				checkPartOutput(t, r, w, j, v.name)
				if s.bands != v.bands || s.calls != len(v.calls) || s.calls != s.adds+s.bands || s.left != m*k || s.right != v.reads*p.l || s.peakWords > m*n || s.external != 0 {
					t.Fatal(v.name, s)
				}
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
				if got := testing.AllocsPerRun(2, func() { p.runTurn(w.dst, 3, v) }); got != 0 {
					t.Fatal(v.name, got)
				}
			}
		}
	}
	t.Log("products", checked, "repaired groups", repaired)
}
