package main

import (
	"math"
	"slices"
	"testing"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/flowcases"
	"fmatrix/internal/single"
)

func TestFlowProducts(t *testing.T) {
	defer single.Start()()
	cases := []struct {
		name, group string
		m, k        int
	}{
		{"fork-plus", "fork", 256, 512},
		{"fork-minus", "fork", 256, 512},
		{"ready-empty", "ready", 512, 512},
		{"ready-arrived", "ready", 512, 512},
		{"opposite", "opposite", 511, 512},
		{"reuse-shared", "reuse", 510, 512},
		{"reuse-distinct", "reuse", 510, 512},
		{"groups-all", "groups", 4096, 128},
		{"groups-eight", "groups", 4096, 128},
		{"groups-scaled", "groups", 4096, 128},
	}
	names := []string{
		"positive", "ready", "guarded", "immediate", "deferred", "credit", "static",
		"lazy", "memo", "direct", "flat", "csc", "cscdiff", "ddc4zero", "dense",
	}
	if single.DoubleSequence != nil {
		names = append(names, "blas", "blas32")
	}
	jobs := flowJobs()
	if len(jobs) != len(cases) || benchpair.Changes != 4 {
		t.Fatal("product roster or timing unit changed")
	}
	for i, j := range jobs {
		c := cases[i]
		if j.Name != c.name || j.Group != c.group || j.M != c.m || j.K != c.k || j.N != 1 {
			t.Fatalf("unexpected job %d: %+v", i, j)
		}
		methods := j.Methods() // validates both four-input cycles before any timing
		if len(methods) != len(names) {
			t.Fatalf("%s: got %d methods", j.Name, len(methods))
		}
		for k, method := range methods {
			if method.Name != names[k] || method.Run == nil || method.Setup != nil ||
				(method.Batch != nil) != (k >= 15) || method.Cap != 0 {
				t.Fatalf("%s method %d: unexpected configuration", j.Name, k)
			}
			if n := testing.AllocsPerRun(5, method.Run); n != 0 {
				t.Fatalf("%s/%s: %.2f allocations per four products", j.Name, method.Name, n)
			}
		}
	}
}

// These inputs are deliberately outside the timed roster. Exercise
// stale destinations, wrapping words and an incomplete last DDC group.
func flowWrapCase() flowcases.Case {
	const lo, hi = math.MinInt64, math.MaxInt64
	return flowcases.Case{
		Name: "wrap-check", Group: "check", M: 4, K: 5, N: 1,
		A: []int64{
			0, 0, 0, 0, 0,
			lo, 1, -1, 0, 0,
			0, 0, 0, -1, 1,
			2, 1, -1, 1, 0,
		},
		B: [4][]int64{
			{0, 0, 0, 0, 0},
			{-1, 4, 4, lo, 1},
			{2, -1, 0, 3, 3},
			{1, lo, 0, hi, -1},
		},
	}
}

func TestFlowUnit(t *testing.T) {
	const lo, hi = math.MinInt64, math.MaxInt64
	c := flowWrapCase()
	want := [4][]int64{
		{0, 0, 0, 0}, {0, lo, lo + 1, hi - 1}, {0, -1, 0, 6}, {0, 0, lo, 1},
	}
	q := flowOracle(c)
	for i := range want {
		if !slices.Equal(q.want[i], want[i]) {
			t.Fatal("unsigned oracle", i, q.want[i])
		}
	}
	calls := 0
	method := q.method("counter", func(y, x []int64) error {
		i := calls % 4
		if &x[0] != &c.B[i][0] || &y[0] != &q.out[0] {
			t.Fatal("input order or destination changed")
		}
		copy(y, want[i])
		calls++
		return nil
	})
	calls = 0
	method.Run()
	if calls != 4 || !slices.Equal(q.out, want[3]) {
		t.Fatal("a repetition must contain exactly four products")
	}
	for _, prefix := range []bool{false, true} {
		c.Prefix = prefix
		for _, m := range flowMethods(c, false) {
			m.Run()
		}
	}
}

func TestFlowPreflightRejectsPartialWrite(t *testing.T) {
	q := flowOracle(flowWrapCase())
	calls := 0
	defer func() {
		if recover() == nil || calls != 4 {
			t.Error("missed an unwritten zero on the fourth product")
		}
	}()
	q.method("partial", func(y, x []int64) error {
		i := calls % 4
		start := 0
		if i == 3 {
			start = 1 // row zero is always zero
		}
		copy(y[start:], q.want[i][start:])
		calls++
		return nil
	})
}
