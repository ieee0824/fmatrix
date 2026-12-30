package main

import (
	"slices"
	"testing"

	"fmatrix/orbit"
)

// Direct row-major int64 oracle, deliberately independent of the
// transformed rows, coefficient extraction and signed tree.
func basisDense(a, x []int64, m, n, w int) []int64 {
	y := make([]int64, m*w)
	for i := range m {
		for k := range n {
			for j := range w {
				y[i*w+j] += a[i*n+k] * x[k*w+j]
			}
		}
	}
	return y
}

func basisCheckedMul(t *testing.T, a []int64, m, n int, p *orbit.BasisPlan) {
	t.Helper()
	if p.Rows() != m || p.Cols() != n || p.WorkLen(0) != 0 || p.WorkLen(1) != n || p.RetainedBytes() == 0 {
		t.Fatal("bad basis metadata")
	}
	for _, w := range []int{1, 2, 7} {
		x := make([]int64, n*w)
		for j := range x {
			x[j] = int64(41*j%97 - 48)
		}
		x[0] = -1 << 63
		if len(x) > 1 {
			x[1] = 1<<63 - 1
		}
		want := basisDense(a, x, m, n, w)
		space := make([]int64, p.WorkLen(w))
		buf := make([]int64, max(n, m)*w)
		copy(buf, x)
		// All checks must precede the first write, including aliasing.
		before := slices.Clone(buf)
		if err := p.Mul(buf[:m*w], buf[:n*w], w, space[:len(space)-1]); err != orbit.ErrWork || !slices.Equal(buf, before) {
			t.Fatal("short work contract", err)
		}
		if err := p.Mul(buf[:m*w-1], buf[:n*w], w, space); err != orbit.ErrShape || !slices.Equal(buf, before) {
			t.Fatal("short output contract", err)
		}
		if err := p.Mul(buf[:m*w], buf[:n*w], w, space); err != nil || !slices.Equal(buf[:m*w], want) {
			t.Fatalf("width=%d alias result mismatch, err=%v", w, err)
		}
		if err := p.Mul(buf[:m*w], x, w, space); err != nil || !slices.Equal(buf[:m*w], want) {
			t.Fatalf("width=%d repeated result mismatch, err=%v", w, err)
		}
	}
}

func TestBasisPublic(t *testing.T) {
	const m, n = 19, 13
	a := make([]int64, m*n)
	b := make([]int64, 2*m)
	for i := range m {
		b[2*i], b[2*i+1] = 1, int64(i)
		for j := range n {
			a[i*n+j] = int64(100*j + i*j*j + 1)
			if i == j {
				a[i*n+j] -= 71
			}
		}
	}
	a[n] = -1 << 63
	a[4*n+3] = 1<<63 - 1
	for _, search := range []orbit.Search{orbit.Neighbors, orbit.Refit, orbit.Complete, orbit.Exact, orbit.SparseExact} {
		for _, objective := range []orbit.Objective{orbit.Residual, orbit.Arithmetic} {
			opt := orbit.Options{Search: search, Objective: objective, Seed: 73}
			left, basis := slices.Clone(a), slices.Clone(b)
			p, err := orbit.CompileSubbasis(left, m, n, basis, 2, opt)
			if err != nil {
				t.Fatal(err)
			}
			clear(left)
			clear(basis)
			s := p.Stats()
			if s.Rank != 2 || s.MaxColumn != 3 || s.MaxRow != 3 || s.References != 2*(m-2) || s.RecoveryProducts != m-2 {
				t.Fatal("wrong recurrence", s)
			}
			mul, add := p.Operations()
			if mul != s.Tree.Residuals+m-2 || add != s.Tree.Residuals+n-s.Tree.RootEdges+2*(m-2) {
				t.Fatal("incorrect operations")
			}
			basisCheckedMul(t, a, m, n, p)
		}
	}
}

func TestBasisGroupContract(t *testing.T) {
	const m, n = 7, 5
	a := make([]int64, m*n)
	for i := range a {
		a[i] = int64(i*i - 31*i)
	}
	opt := orbit.Options{Search: orbit.Exact, Objective: orbit.Arithmetic}
	labels := []int{2, 0, 1, 0, 2, 0, 1}
	p, err := orbit.CompileGroupSubbasis(a, m, n, labels, 3, []int64{1, 0, 1, 1, 1, 2}, 2, opt)
	if err != nil {
		t.Fatal(err)
	}
	clear(labels)
	basisCheckedMul(t, a, m, n, p)
	if p.Stats().MaxColumn != 3 || p.Stats().References != m-3+2 {
		t.Fatal(p.Stats())
	}
	for _, r := range []int{0, 1} {
		b := []int64{1}
		p, err := orbit.CompileGroupSubbasis(a, m, n, nil, 1, b[:r], r, opt)
		if err != nil {
			t.Fatal(err)
		}
		basisCheckedMul(t, a, m, n, p)
	}
	for _, labels := range [][]int{nil, {0, 1, 0, 1, 0, 1, 0}, {0, 1, 2, 1, 0, 3, 1}, {0, -1, 0, 1, 2, 2, 1}} {
		if _, err := orbit.CompileGroupSubbasis(a, m, n, labels, 3, nil, 0, opt); err != orbit.ErrShape {
			t.Fatal("bad group labels", labels, err)
		}
	}
	if _, err := orbit.CompileGroupSubbasis(a, m, n, labels, 1, nil, 0, opt); err != orbit.ErrShape {
		t.Fatal("g=1 requires no labels")
	}
	for _, b := range [][]int64{{2, 0, 0, 0, 0, 0, 0}, {1, 2, 2, 2, 2, 2, 2}} {
		if _, err := orbit.CompileSubbasis(a, m, n, b, 1, opt); err != orbit.ErrSubbasis {
			t.Fatal("unusable even pivot", b, err)
		}
	}
	var absent *orbit.BasisPlan
	if absent.WorkLen(3) != 0 || absent.Mul(nil, nil, 1, nil) != orbit.ErrShape {
		t.Fatal("nil plan")
	}
}
