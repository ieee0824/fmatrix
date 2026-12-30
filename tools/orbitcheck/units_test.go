package main

import (
	"slices"
	"testing"

	"fmatrix/internal/matrixcases"
	"fmatrix/orbit"
)

func TestParityDrift(t *testing.T) {
	for _, n := range []int{2, 3, 4, 5, 16, 32, 64, 128, 256} {
		if testing.Short() && n > 64 {
			continue
		}
		a := matrixcases.ParityDrift(n)
		m := a.M
		old, e := orbit.Compile(a.A, m, n, orbit.Options{Search: orbit.Exact, Objective: orbit.Arithmetic})
		if e != nil {
			t.Fatal(e)
		}
		first := old.Pack()
		second, e := orbit.CompileUnits(a.A, m, n, nil, 1, orbit.UnitOptions{Search: orbit.Exact})
		if e != nil {
			t.Fatal(e)
		}
		r, s := first.Operations()
		u, v := second.Operations()
		price := 2*m + (n-1)*(n+4)
		if old.Stats().Price != 2*m+(n-2)*(2*n+5)+2*n+7 || u+v != price ||
			r+s != price+(n-2)*(n-1) {
			t.Fatalf("n=%d old=%d packed=%d unit=%d", n, old.Stats().Price, r+s, u+v)
		}
		// The last six rows are constant, the n preceding rows carry
		// one additional unit in a distinct column. Recovering each
		// individual x from y and its total checks full column rank.
		for _, w := range []int{1, 4} {
			x := matrixcases.Inputs(n, w, 55661, false)
			want := matrixcases.Product(a.A, x, m, n, w)
			for _, p := range []*orbit.Packed{first, second} {
				y := make([]int64, m*w)
				if e := p.Mul(y, x, w, make([]int64, p.WorkLen(w))); e != nil || !slices.Equal(want, y) {
					t.Fatal(n, w, e)
				}
				for r := range w {
					var sum int64
					for j := range n {
						sum += x[j*w+r]
					}
					for j := range n {
						i := n + j + 1
						if y[i*w+r]-int64((i+1)*(4*n+8))*sum != x[j*w+r] {
							t.Fatal("rank witness")
						}
					}
				}
			}
		}
		t.Logf("n=%d m=%d proxy=%d packed=%d units=%d", n, m, old.Stats().Price, r+s, u+v)
	}
}
