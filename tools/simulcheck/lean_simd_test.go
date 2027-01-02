//go:build goexperiment.simd

package main

import (
	"math"
	"testing"

	"fmatrix/internal/depthplan"
	"fmatrix/internal/single"
)

func leanCheckWork(t *testing.T, p *leanPlan, v leanMode, s leanStats) {
	t.Helper()
	reads, external := len(v.parts)*p.n*p.k, 0
	if v.stay {
		reads = p.n * p.k
	}
	if v.external {
		external = (p.t + p.n) * p.k
	}
	if s.left != p.t*p.k || s.right != reads || s.live > p.m*p.n || s.live < p.t*p.n || s.external != external || s.calls != depthplan.Calls(v.parts) || s.calls != s.adds+len(v.parts) || s.g*s.g <= s.bound {
		t.Fatal(p.m, p.k, p.n, v, s)
	}
}
func TestLeanProducts(t *testing.T) {
	if single.SGEMMAdd == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	checked, repaired, pairs := 0, 0, 0
	for ix, z := range [][3]int{
		{5, 1, 5}, {6, 19, 5}, {7, 37, 10}, {8, 89, 15}, {9, 109, 25},
		{10, 512, 15}, {31, 1024, 10}, {57, 1536, 35}, {82, 2048, 20}, {68, 3072, 55}, {109, 3072, 80}, {512, 128, 80},
	} {
		m, k, n := z[0], z[1], z[2]
		r := drawTritSource(rectCase{"lean-test", m, k, n, 611079 + uint64(ix)}, 3072)
		for i := range k {
			r.a[i] = 1
			r.a[(m-1)*k+i] = -1
		}
		for i := range r.b[0] {
			r.b[0][i] = 1
			if i/n < k/2 {
				r.b[1][i] = -1
			} else {
				r.b[1][i] = 1
			}
			r.b[2][i] = int8(1 - 2*(i/n%2))
		}
		r.reference()
		p := r.leanPlan()
		if len(p.left) != (m*k+4)/5 {
			t.Fatal("storage")
		}
		mem := make([]float32, m*n+2)
		mem[0], mem[len(mem)-1] = 23, 42
		w := &rowWork{dst: mem[1 : len(mem)-1 : len(mem)-1]}
		var row []byte
		if m%2 == 0 {
			row = packRowBytes(r.a, m, k).five
		}
		for j := range r.b {
			if row != nil {
				s := p.rowPair(w.dst, row, j)
				checkPartOutput(t, r, w, j, "rowpair")
				pairs += s.groups
			}
			var tagged, main leanStats
			for _, v := range p.modes() {
				if len(v.parts) == 0 {
					if !v.stay && v.name != "whole" {
						t.Fatal(z, v)
					}
					continue
				}
				for i := range w.dst {
					w.dst[i] = float32(math.NaN())
				}
				var ext []float32
				if v.external {
					ext = make([]float32, (p.t+n)*k)
				}
				s := p.runLean(w.dst, ext, j, v)
				leanCheckWork(t, p, v, s)
				checkPartOutput(t, r, w, j, v.name)
				if v.name == "lean" {
					main = s
				}
				if (v.policy == leanColumn || v.policy == leanTree) && s != main {
					t.Fatal("embedded maximum", z, j, s, main)
				}
				if v.policy == leanMark {
					tagged = s
				}
				if v.policy == leanBit && p.marked[j] != nil && s != tagged {
					t.Fatal("inconsistent guard", z, j, s, tagged)
				}
				if mem[0] != 23 || mem[len(mem)-1] != 42 {
					t.Fatal("bounds")
				}
				if ix == 11 && j == 3 {
					if got := testing.AllocsPerRun(2, func() { p.runLean(w.dst, ext, j, v) }); got != 0 {
						t.Fatal("alloc", v.name, got)
					}
				}
				checked++
				repaired += s.groups
			}
		}
	}
	if repaired == 0 || pairs == 0 {
		t.Fatal("untested repair")
	}
	t.Log("products", checked, "repaired groups", repaired, "retried pairs", pairs)
}
