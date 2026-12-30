package main

import (
	"fmatrix/internal/matrixcases"
	"testing"

	"fmatrix/orbit"
)

func basisGrid(q int, damage bool) (a, b []int64, labels []int) {
	return matrixcases.BasisGrid(q, damage)
}

func TestBasisGrid(t *testing.T) {
	t.Log("q,n,damage,direct,signed,groups,subbasis,mul,add,retained_B,work_one_B")
	cases := []struct {
		q                  int
		damage             bool
		groups, compressed int
	}{
		{4, false, 512, 280}, {4, true, 512, 351},
		{8, false, 4287, 1357}, {8, true, 4475, 1787},
		{12, false, 14351, 3045}, {12, true, 14923, 4039},
		{16, false, 33791, 5513}, {16, true, 34683, 7205},
	}
	for _, f := range cases {
		if testing.Short() && f.q > 8 {
			continue
		}
		q, n, g := f.q, f.q*f.q, 4*f.q
		a, b, labels := basisGrid(q, f.damage)
		opt := orbit.Options{Search: orbit.Exact, Objective: orbit.Arithmetic}
		raw, err := orbit.CompileGroups(a, n, n, nil, 0, opt)
		if err != nil {
			t.Fatal(err)
		}
		group, err := orbit.CompileGroups(a, n, n, labels, g, opt)
		if err != nil {
			t.Fatal(err)
		}
		p, err := orbit.CompileGroupSubbasis(a, n, n, labels, g, b, 2, opt)
		if err != nil {
			t.Fatal(err)
		}
		basisCheckedMul(t, a, n, n, p)
		for _, u := range []*orbit.Plan{raw, group} {
			x := make([]int64, n)
			for j := range n {
				x[j] = int64(j%23 - 11)
			}
			y := make([]int64, n)
			if err := u.Mul(y, x, 1, make([]int64, u.WorkLen(1))); err != nil {
				t.Fatal(err)
			}
			want := basisDense(a, x, n, n, 1)
			for i := range n {
				if y[i] != want[i] {
					t.Fatal("control", q, f.damage, i)
				}
			}
		}
		rp, ra := raw.Operations()
		gp, ga := group.Operations()
		mul, add := p.Operations()
		s := p.Stats()
		t.Logf("%d,%d,%t,%d,%d,%d,%d,%d,%d,%d,%d", q, n, f.damage, 2*n*n, rp+ra, gp+ga, mul+add, mul, add, p.RetainedBytes(), 8*p.WorkLen(1))
		if rp+ra != 2*n*n || gp+ga != f.groups || mul+add != f.compressed {
			t.Fatalf("disagreement with independent integer fixture %+v", f)
		}
		if s.Rank != 2 || s.MaxRow != 3 || s.MaxColumn > 4 || s.References != n+g-4 || s.RecoveryProducts != g-2 {
			t.Fatal("recovery count", s)
		}
	}
}
