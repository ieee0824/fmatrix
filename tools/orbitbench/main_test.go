package main

import (
	"bytes"
	"encoding/csv"
	"io"
	"math"
	"slices"
	"testing"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/matrixcases"
	"fmatrix/internal/single"
)

func TestRosters(t *testing.T) {
	for _, c := range []struct {
		cohort       string
		count, setup int
	}{
		{"synthetic", 34, 18}, {"weights", 7, 2}, {"parity", 4, 2}, {"basis", 8, 4},
	} {
		f := cases(c.cohort, "")
		if len(f) != c.count || len(jobs(f, "product")) != 2*c.count || len(jobs(f, "setup")) != c.setup {
			t.Fatal(c)
		}
	}
	if benchpair.Changes != 4 {
		t.Fatal("measurement unit")
	}
	// The benchmark's public fixture directory is relative to the
	// repository root. Test its shapes with a small binary sample.
	a := instance{cohort: "public", Matrix: matrixcases.Matrix{Name: "test", Family: "public", M: 65, K: 16, A: make([]int64, 65*16)}}
	for i := range a.A {
		if i%7 == 0 || i%59 == 0 {
			a.A[i] = 1
		}
	}
	if len(roster(a)) != 15 {
		t.Fatal(roster(a))
	}
	testMethods(t, a)
}

func testMethods(t *testing.T, a instance) {
	t.Helper()
	defer single.Start()()
	before := slices.Clone(a.A)
	names := roster(a)
	if a.cohort != "basis" && single.DoubleSequence != nil {
		names = append(names, "blas")
		if a.small() {
			names = append(names, "blas32")
		}
	}
	for _, n := range []int{1, 4, 0} {
		ms := methods(a, n)
		want := names
		if n == 0 {
			want = names[1:]
		}
		if len(ms) != len(want) {
			t.Fatal("method count", n, len(ms), want)
		}
		for j, z := range ms {
			if z.Name != want[j] || z.Run == nil || n == 0 && z.Cap < 1 || n > 0 && z.Cap != 0 {
				t.Fatal(n, j, z)
			}
			if n > 0 {
				if c := testing.AllocsPerRun(3, z.Run); c != 0 {
					t.Fatal(a.Name, z.Name, n, c)
				}
			} else {
				z.Run()
			}
		}
		if !slices.Equal(before, a.A) {
			t.Fatal("mutated", a.Name)
		}
	}
}

func TestIndependentProducts(t *testing.T) {
	for _, set := range []string{"basis", "parity", "synthetic"} {
		f := cases(set, "")
		testMethods(t, f[1].load())
	}
	a := instance{cohort: "basis", Matrix: matrixcases.Matrix{M: 3, K: 3, A: []int64{0, 1, 0, 1, math.MinInt64, -1, 0, 0, math.MaxInt64}}}
	for _, n := range []int{1, 4} {
		q := queries(a, n)
		for _, name := range []string{"dense", "csr", "path", "refit", "packed", "hamming", "signed", "unit", "guess", "blind", "exact", "ddc4zero"} {
			q.method(name, compile(a, name)).Run()
		}
	}
}

func TestCounts(t *testing.T) {
	f := cases("synthetic", "")
	var b bytes.Buffer
	counts(&b, io.Discard, f, "branch-m64-k64-g4-e3")
	rows, e := csv.NewReader(&b).ReadAll()
	if e != nil || len(rows) != 15 || len(rows[0]) != 21 {
		t.Fatal(e, len(rows))
	}
	for _, r := range rows[1:] {
		if len(r[6]) != 64 || r[20] != "1280" {
			t.Fatal(r)
		}
		if (r[7] == "known") != (r[8] == "labels") {
			t.Fatal(r)
		}
	}
}
