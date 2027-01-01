//go:build goexperiment.simd

package main

import (
	"math"
	"testing"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

func TestDepthRoute(t *testing.T) {
	if shiftRoute(127, 127, 1000, 1000) != checked || shiftRoute(1000, 1000, 85, 85) != direct || shiftRoute(math.MaxInt, math.MaxInt, math.MaxInt, math.MaxInt) != ordinary {
		t.Fatal("large supports")
	}
}

func TestRectInplace(t *testing.T) {
	if single.SGEMM == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	// Odd shapes exercise the scalar tail. A long inner dimension
	// has one pair in each of the exact, checked and fallback modes.
	const m, k, n = 23, 256, 19
	var a six
	var b [benchpair.Changes]six
	for i := range count {
		a[i] = make([]int8, m*k)
		for row := range m {
			for j := range []int{64, 127, 256}[i/2] {
				a[i][row*k+j] = 1 - 2*int8(row%2)
			}
		}
		for h := range b {
			b[h][i] = make([]int8, k*n)
			for j := range k * n {
				b[h][i][j] = 1 - 2*int8((j%n+h)%2)
			}
		}
	}
	r := prepareRect(a, b, m, k, n)
	for j := range b {
		for i, mode := range []route{direct, checked, ordinary} {
			if r.pairs[j][i].route != mode {
				t.Fatal(j, i, mode)
			}
		}
	}
	r.methods(false)
	var out [count][]float32
	for i := range out {
		out[i] = make([]float32, m*n)
	}
	if r.run(0, &out, nil) != 1 {
		t.Fatal("missing carry")
	}
}

func TestDepthCases(t *testing.T) {
	if single.SGEMM == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, c := range rectCases {
		a, b := c.inputs()
		r := prepareRect(a, b, c.m, c.k, c.n)
		for _, m := range r.methods(false) {
			if testing.AllocsPerRun(1, m.Run) != 0 {
				t.Fatal(c, m.Name)
			}
		}
		var counts [3]int
		var out [count][]float32
		tmp := make([]float32, c.m*c.n)
		for h := range out {
			out[h] = make([]float32, len(tmp))
		}
		repaired := 0
		for j := range b {
			repaired += r.run(j, &out, nil)
			for _, p := range r.pairs[j] {
				counts[p.route]++
				if p.route == ordinary {
					continue
				}
				single.SGEMM(tmp, p.left, p.right, c.m, c.k, c.n, c.k)
				for i := range c.m {
					for col := range c.n {
						var s int64
						for h := range c.k {
							s += int64(p.left[i*c.k+h]) * int64(p.right[h*c.n+col])
						}
						if float64(s) != float64(tmp[i*c.n+col]) {
							t.Fatal("packed output", c, i, col)
						}
					}
				}
			}
		}
		t.Log(c.name, "fallback/direct/checked", counts, "recomputed high matrices", repaired)
	}
}
