//go:build goexperiment.simd

package main

import (
	"simd"
	"testing"

	"fmatrix/internal/single"
)

func TestLongGuard(t *testing.T) {
	for v := -2895; v <= 2895; v++ {
		if ((v+1024)&2048 == 0) != (v >= -1024 && v <= 1023) {
			t.Fatal(v)
		}
	}
	n := 16*simd.Float32s{}.Len() + 3
	l, h := make([]float32, n), make([]float32, n)
	for i := range n {
		for _, v := range []int{-2895, -2048, -1025, -1024, -1, 0, 1023, 1024, 2048, 2895} {
			for j := range n {
				h[j] = 2895 * 4096
			}
			h[i] += float32(v)
			bad := checkedLong(l, h)
			if bad != (v < -1024 || v >= 1024) || !bad && (l[i] != float32(v) || h[i] != 2895) {
				t.Fatal(i, v, bad)
			}
		}
	}
}

func TestLongProducts(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, s := range []string{"uniform", "rich", "positive"} {
		for _, k := range []int{2047, 2048, 2895} {
			c := longCase{rectCase{"small", 17, k, 67, 11}, s}
			r := c.draw()
			for _, m := range makeLong(r) {
				if testing.AllocsPerRun(1, m.Run) != 0 {
					t.Fatal(c, m.Name)
				}
			}
			p, w := r.longWork()
			if s == "positive" && p.product(r, w, 0, false) != (k > 2047) {
				t.Fatal(s, k, p.check)
			}
			for i := range r.a {
				r.a[i] = 1 - 2*int8((i/k)%2)
			}
			for j, b := range r.b {
				for i := range b {
					b[i] = 1 - 2*int8((j+i%r.n)%2)
				}
			}
			r.reference()
			makeLong(r)
		}
	}
}

func TestLongActual(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, c := range longCases() {
		r := c.draw()
		p, w := r.longWork()
		count := 0
		for j := range r.b {
			if p.product(r, w, j, false) {
				count++
			}
		}
		t.Log(c.name, "checked", p.check, "repairs", count)
	}
}
