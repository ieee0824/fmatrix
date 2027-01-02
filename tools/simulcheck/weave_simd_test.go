//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/single"
	"math"
	"testing"
)

func TestWeaveProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	const m = 7
	for _, z := range [][3]int{
		{1, 10, 1}, {37, 20, 37}, {800, 10, 800}, {857, 20, 857}, {858, 20, 858},
		{896, 20, 857}, {1024, 20, 858}, {1152, 20, 1152}, {1152, 30, 857},
	} {
		k, q, support := z[0], z[1], z[2]
		n := 24 * q
		r := drawTritSource(rectCase{"weave", m, k, n, 609}, 1152)
		for i := range m {
			for l := range k {
				if l >= support {
					r.a[i*k+l] = 0
					continue
				}
				if i == 0 || i == 1 || i+1 == m {
					r.a[i*k+l] = 1
				}
				if i == 1 && l >= support/2 {
					r.a[i*k+l] = -1
				}
			}
		}
		for u := range r.b[1] {
			l, col := u/n, u%n
			r.b[1][u] = 1
			r.b[2][u] = 0
			if col < 8*q && l < 400 {
				r.b[2][u] = 1
			}
			r.b[3][u] = 0
			if col >= 8*q && col < 16*q && l%3 != 1 {
				r.b[3][u] = 1
			}
		}
		r.reference()
		p := r.wePlan()
		if p.denseRow != (support > 857) {
			t.Fatal(k, support, p.denseRow)
		}
		buf := make([]float32, m*n+2)
		buf[0], buf[len(buf)-1] = 567, 765
		out := &rowWork{dst: buf[1 : len(buf)-1 : len(buf)-1]}
		full := make([]float32, (m+p.width)*k)
		for j := range r.b {
			for _, v := range weVariants() {
				for i := range out.dst {
					out.dst[i] = float32(math.NaN())
				}
				var work []float32
				if v.single {
					work = full
				}
				s := p.run(out.dst, work, j, v)
				checkPartOutput(t, r, out, j, v.name)
				if s.blind != (p.denseRow || v.policy == weBlind) {
					t.Fatal("policy", v, s)
				}
				if v.single && s.calls != 1 || !v.single && s.peak*(m+p.width)+m*p.width > m*n {
					t.Fatal("space", v, s)
				}
				if j == 1 && k >= 800 && (s.main == 0 || s.check == 0 || s.redo == 0) {
					t.Fatal("missing overflow", z, v, s)
				}
				if j == 2 && k >= 800 && (s.lanes == 0 || s.main != 0) {
					t.Fatal("missing finite check failure", z, v, s)
				}
				if buf[0] != 567 || buf[len(buf)-1] != 765 {
					t.Fatal("overwritten guard")
				}
			}
		}
	}
}

func TestWeaveNoAllocation(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	p := drawTritSource(rectCase{"weave-alloc", 13, 35, 480, 609}, 1152).wePlan()
	dst := make([]float32, p.m*p.n)
	tmp := make([]float32, (p.m+p.width)*p.k)
	for _, v := range weVariants() {
		if n := testing.AllocsPerRun(5, func() { p.run(dst, tmp, 0, v) }); n != 0 {
			t.Fatal(v, n)
		}
	}
}
