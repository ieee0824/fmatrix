package main

import (
	"runtime"
	"runtime/debug"
	"slices"
	"testing"

	"fmatrix/internal/single"
)

func TestAxisProducts(t *testing.T) {
	defer single.Start()()
	// AllocsPerRun reads process-wide counters. Match the timing
	// schedule by completing GC after setup, outside the single run.
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	for _, c := range append(axisCases(), rectCase{"unit", 1, 1, 1, 1}, rectCase{"odd", 11, 2047, 7, 2}, rectCase{"even", 10, 2047, 6, 3}) {
		r := drawRows(c)
		methods := makeAxis(r)
		runtime.GC()
		for _, m := range methods {
			if n := testing.AllocsPerRun(1, m.Run); n != 0 {
				t.Fatal(c, m.Name, "allocations", n)
			}
		}
		if r.m <= 11 {
			for j := range r.a {
				r.a[j] = 1 - 2*int8((j/r.k)%2)
			}
			for j, b := range r.b {
				for i := range b {
					b[i] = 1 - 2*int8((i%r.n+j)%2)
				}
			}
			r.reference()
			makeAxis(r)
		}
	}
}

func TestAxisWork(t *testing.T) {
	// Count the nonzero scaled row additions in the actual left inputs.
	// N is the right width, so changing the right values cannot affect them.
	for _, c := range axisCases() {
		r := drawRows(c)
		h := (r.m + 1) / 2 * r.k
		a, both, union := 0, 0, 0
		for i, v := range r.a {
			if v != 0 {
				a++
			}
			if i < h {
				var u int8
				if i+h < len(r.a) {
					u = r.a[i+h]
				}
				if v*u != 0 {
					both++
				}
				if int(v)+4096*int(u) != 0 {
					union++
				}
			}
		}
		if union != a-both || 2*both > a {
			t.Fatal(c, a, both, union)
		}
		t.Logf("%s M=%d K=%d N=%d a=%d c=%d normal=%d rows=%d cols=%d", c.name, c.m, c.k, c.n, a, both, a*c.n, union*c.n, a*((c.n+1)/2))
	}
}

func TestWidths(t *testing.T) {
	defer single.Start()()
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	left := map[uint64][]int8{}
	for _, c := range widthCases() {
		r := drawRows(c)
		if x, ok := left[c.seed]; ok && !slices.Equal(x, r.a) {
			t.Fatal("changed left", c)
		}
		left[c.seed] = r.a
		methods := makeAxis(r)
		runtime.GC()
		for _, q := range methods {
			if n := testing.AllocsPerRun(1, q.Run); n != 0 {
				t.Fatal(c, q.Name, n)
			}
		}
	}
}

func TestAxisSupportCount(t *testing.T) {
	// Exact for any pairing. Test all 3^8 signed columns with four pairs.
	for i := range 6561 {
		var x [8]float32
		a, c, v := 0, 0, i
		for j := range x {
			x[j] = float32(v%3 - 1)
			v /= 3
			if x[j] != 0 {
				a++
			}
			if j >= 4 && x[j]*x[j-4] != 0 {
				c++
			}
		}
		nz := 0
		for _, value := range axisFold(x[:], 1, 8) {
			if value != 0 {
				nz++
			}
		}
		if nz != a-c || 2*nz < a {
			t.Fatal(x, nz, a, c)
		}
	}
}
