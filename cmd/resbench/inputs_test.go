package main

import (
	"fmatrix/residual"
	"math"
	"testing"
)

func TestChecks(t *testing.T) {
	for _, kind := range []string{"step", "cross", "rows", "walk", "floatwalk", "permuted", "rapid", "sparse", "dense", "random", "diagonal", "distinct"} {
		p := generate(kind+":19x27x15", 17)
		e := experiment{problem: p, ref: p.reference(), stats: map[string]info{}, names: []string{"go", "blocked", "patch", "csr", "spmm", "chain", "left", "runs", "first", "tree", "tree-left"}}
		e.setup(3, 0)
		if len(e.methods) != len(e.names) {
			t.Fatal(kind)
		}
	}
}

// Regression for the exploratory run: the inputs round-trip perfectly,
// but unrestricted differencing can have higher error than dense GEMM.
func TestLongUnstructuredPath(t *testing.T) {
	p := generate("random:256", 17)
	q, err := residual.Prepare(p.a, p.b, p.m, p.k, p.n, residual.Options{})
	if err != nil {
		t.Fatal(err)
	}
	q.MulRuns(p.c, make([]uint64, q.ScratchWords()))
	ref := p.reference()
	worst := 0.
	for i, x := range p.c {
		worst = max(worst, math.Abs(float64(x)-ref.sum[i])/ref.norm[i])
	}
	t.Logf("maximum error scaled by |A||B| %.6g", worst)
	if !(worst > 2e-5) {
		t.Fatal("expected a counterexample to unrestricted path accuracy")
	}
}
