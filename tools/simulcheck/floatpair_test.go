package main

import (
	"testing"

	"fmatrix/internal/single"
)

func TestFloatBoundary(t *testing.T) {
	for _, tc := range [][5]int{
		{63, 63, 63, 63, 512},
		{64, 64, 64, 64, 401},
		{100, 100, 100, 100, 401},
		{101, 101, 101, 101, 0},
		{128, 63, 128, 128, 512},
		{128, 128, 128, 63, 512},
		{128, 128, 128, 128, 0},
	} {
		if got := pairBase(tc[0], tc[1], tc[2], tc[3]); got != tc[4] {
			t.Fatal(tc, got)
		}
	}
	// Replacing one low +1 by zero at depth 64 leaves an odd
	// product above 2^24. An FP32 result cannot hold its low bit.
	const odd = 63*513*513 + 512*513
	if int(float32(odd)) == odd {
		t.Fatal("counterexample")
	}
	for _, d := range []int{512, 401} {
		var v [1]float32
		var lo, hi [1]int32
		for l := -128; l <= 128; l++ {
			for m := -(d - 1) / 2; m <= (d-1)/2; m++ {
				for _, h := range []int{-128, -104, -103, -64, -63, -1, 0, 1, 63, 64, 103, 104, 128} {
					x := l + d*m + d*d*h
					if x > 1<<24 || x < -(1<<24) {
						continue
					}
					v[0] = float32(x)
					separate(lo[:], hi[:], v[:], d)
					if int(lo[0]) != l || int(hi[0]) != h {
						t.Fatal(d, l, m, h, lo, hi)
					}
				}
			}
		}
	}
}

func TestFloatPlans(t *testing.T) {
	defer single.Start()()
	for caseIndex, c := range pairCases {
		n := c.n
		a, b := inputs(n, c.rowCount)
		if c.rowCount != 0 {
			for _, x := range a.raw {
				if support(x, n) != c.rowCount {
					t.Fatal("left support", c.name)
				}
			}
		}
		counts := map[int]int{}
		tmp := make([]float32, n*n)
		for _, group := range pairPlans(a, b, n) {
			for _, p := range group {
				counts[p.d]++
				if p.d == 0 || single.SGEMM == nil {
					continue
				}
				single.SGEMM(tmp, p.left, p.right, n, n, n, n)
				for i := range n {
					for j := range n {
						var sum int64
						for k := range n {
							sum += int64(p.left[i*n+k]) * int64(p.right[k*n+j])
						}
						if float64(tmp[i*n+j]) != float64(sum) {
							t.Fatal("packed dot", c.name, p.d, i, j)
						}
					}
				}
			}
		}
		t.Log(c.name, counts)
		expected := [...]int{401, 401, 512, 0}
		if counts[expected[caseIndex]] != len(b)*count/2 {
			t.Fatal("unexpected schedule", c.name, counts)
		}
		if single.SGEMM != nil {
			for _, m := range methods(n, c.rowCount, true) {
				if v := testing.AllocsPerRun(1, m.Run); v != 0 {
					t.Fatalf("%s %s: %g allocations", c.name, m.Name, v)
				}
			}
		}
	}
}
