package productgrid

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestPeaks(t *testing.T) {
	for _, axes := range [][]Axis{
		{{2, 2}}, {{3, 1}}, {{7, 3}}, {{2, 1}, {2, 1}, {9, 1}},
		{{3, 1}, {3, 2}, {4, 3}, {5, 5}}, {{2, 1}, {2, 3}, {2, 7}, {2, 1}, {2, 3}, {2, 1}, {2, 1}, {2, 1}},
	} {
		for seed := range uint64(7) {
			a, n := generate(axes, seed)
			p, e := CompilePeaks(a, n)
			if e != nil {
				t.Fatal(axes, seed, e)
			}
			q, e := Compile(a, n)
			if e != nil || q.Stats() != p.Stats() {
				t.Fatal(axes, e)
			}
			checkProducts(t, a, n, p)
		}
	}
	for _, a := range [][]int64{{math.MinInt64, 1, 1, math.MinInt64}, {math.MaxInt64, 1, -1, -math.MaxInt64}, {1, -2, 2, -1}, {-15, 48, 20, -16}} {
		p, err := CompilePeaks(a, 2)
		if err != nil {
			t.Fatal(a, err)
		}
		checkProducts(t, a, 2, p)
	}
	for _, a := range [][]int64{{1, 1, 1, 4}, {12, 12, 12, 144}, {1, 2, 1, 2}, {1, 2, 3, 0}, {2, 1, 1, 3}, {1, 1, -1, 1}} {
		if _, e := CompilePeaks(a, 2); e != ErrGrid {
			t.Fatal(a, e)
		}
	}
	if _, e := CompilePeaks(nil, 0); e != ErrShape {
		t.Fatal("shape")
	}
	// A change away from extrema can preserve the whole witness
	// table and all axis cross ratios. Certification must still run.
	a := make([]int64, 9*9)
	for i := range 9 {
		for j := range 9 {
			v := int64(100)
			if i%3 == j%3 {
				v *= 2
			}
			if i/3 == j/3 {
				v *= 2
			}
			a[i*9+j] = v
		}
	}
	for _, v := range []int64{101, -100} {
		a[4*9+8] = v
		if peaks(a, 9) == nil {
			t.Fatal("not a hard negative")
		}
		if _, e := CompilePeaks(a, 9); e != ErrGrid {
			t.Fatal("unchecked", v)
		}
	}
}

func TestAgreement(t *testing.T) {
	r := rand.New(rand.NewPCG(87, 222))
	for trial := 0; trial < 3500; trial++ {
		n := 2 + r.IntN(10)
		a := make([]int64, n*n)
		for i := range a {
			a[i] = int64(1 + r.IntN(6))
		}
		if trial%2 == 0 {
			a, _ = generate([]Axis{{n, 1}}, r.Uint64())
			q := r.IntN(n * n)
			a[q] += int64(r.IntN(5) - 2)
		}
		_, e := Compile(a, n)
		_, f := CompilePeaks(a, n)
		if e != f {
			t.Fatal(n, e, f, a)
		}
	}
}
