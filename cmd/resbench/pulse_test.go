package main

import (
	"fmatrix/residual"
	"fmt"
	"slices"
	"testing"
)

func TestPulseTheory(t *testing.T) {
	var count int
	for n := 2; n <= 40; n++ {
		for d := 1; d <= n/2; d++ {
			p := generate(fmt.Sprintf("pulse%d:%d", d, n), uint64(42+count))
			for h := range n {
				for _, col := range []bool{true, false} {
					x := func(i int) float32 {
						if col {
							return p.a[i*n+h]
						}
						return p.b[h*n+i]
					}
					if x(h) != float32(1+2*d) {
						t.Fatal("diagonal")
					}
					num := 0
					for i := range n {
						if x(i) != 1 {
							if x((i+1)%n) != 1 || x(i) < 2 {
								t.Fatal("adjacent or missing")
							}
							num++
						}
					}
					if num != d {
						t.Fatal("wrong pulse count")
					}
				}
			}
			r := p.reference()
			raw := p
			raw.kind = "plain"
			dense := raw.reference()
			for h, v := range r.events {
				if float64(v) != dense.sum[h] {
					t.Fatal(n, d, h)
				}
			}
			l, err := residual.Prepare(p.a, p.b, n, n, n, residual.Options{})
			if err != nil {
				t.Fatal(err)
			}
			lo, hi := int64(4*n*d*d), int64(n*(2*d+1)*(2*d+1))
			if actual := l.Stats().Products; actual < lo || actual > hi {
				t.Fatal(n, d, actual)
			}
			for i, build := range []func() (*residual.StateProduct, error){l.Separate, l.PreferConstant, func() (*residual.StateProduct, error) { return l.Center(0) }} {
				q, err := build()
				if err != nil || q.Products() != int64(n*(d+1)*(d+1)) || i > 0 && !q.ConstantRight() || !q.PeakGrid().Exact() {
					t.Fatal(n, d, i, err)
				}
				q.Mul(p.c, make([]float32, q.WorkFloats()), make([]uint64, q.ScratchWords()))
				if !slices.Equal(p.c, r.events) {
					t.Fatal(n, d, i)
				}
			}
			count++
		}
	}
	t.Log("pulse pairs", count)
}
