package blockstar

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestUnimodular(t *testing.T) {
	for _, z := range []struct {
		h, w, r int
		a       []int64
	}{
		{1, 1, 0, []int64{0}},
		{2, 2, 1, []int64{4, 6, 6, 9}},
		{3, 4, 1, []int64{0, -12, 6, 3, 0, 20, -10, -5, 0, 0, 0, 0}},
		{3, 4, 2, []int64{0, 1, 2, 3, 0, 2, 4, 6, 7, 6, 5, 4}},
		{3, 3, 2, []int64{0, 0, 0, math.MinInt64, 1, 2, 1, math.MaxInt64, 2}},
		{2, 2, 2, []int64{math.MaxInt64, 2, 1, 0}},
	} {
		f, r, e := SplitRows(z.a, z.h, z.w)
		if e != nil || r != z.r || !f.check(z.a) {
			t.Fatal(z, f, r, e)
		}
	}
	for _, b := range []int{8, 16} {
		a := make([]int64, b*b)
		for i := range a {
			a[i] = 1 + int64((191*i)%127)
		}
		f, r, e := SplitRows(a, b, b)
		if e != nil || r != map[int]int{8: 2, 16: 5}[b] || !f.check(a) || len(f.Factors) != 2 {
			t.Fatal(r, e, f)
		}
	}
}

func TestIntegerRanks(t *testing.T) {
	rng := rand.New(rand.NewPCG(1751, 9))
	for trial := range 500 {
		h, w := 2+rng.IntN(6), 2+rng.IntN(7)
		r := 1 + rng.IntN(min(h, w)-1)
		u, v := make([]int64, h*r), make([]int64, r*w)
		for i := range h {
			for j := range r {
				if i == j {
					u[i*r+j] = 1
				} else if i >= r {
					u[i*r+j] = rng.Int64N(15) - 7
				}
			}
		}
		for i := range r {
			for j := range w {
				if i == j {
					v[i*w+j] = 1
				} else if j >= r {
					v[i*w+j] = rng.Int64N(15) - 7
				}
			}
		}
		a := make([]int64, h*w)
		for i, x := range rng.Perm(h) {
			for j := range w {
				for k := range r {
					a[i*w+j] += u[x*r+k] * v[k*w+j]
				}
			}
		}
		f, rank, e := SplitRows(a, h, w)
		if e != nil || rank != r || !f.check(a) {
			t.Fatal(trial, r, rank, e, f)
		}
	}
	f := Chain{Widths: []int{1, 2, 1}, Factors: [][]int64{{math.MaxInt64, math.MaxInt64}, {2, -2}}}
	if !f.check([]int64{0}) || f.check([]int64{1}) {
		t.Fatal("exact cancellation")
	}
	f.Factors[1][1] = 0
	if f.check([]int64{-2}) {
		t.Fatal("wrapped false positive")
	}
}
