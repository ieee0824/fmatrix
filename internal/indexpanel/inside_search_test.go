//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"testing"
)

func insideRef(t *testing.T, x []int8, m, k int, products bool) {
	t.Helper()
	s, d, e := axisInput(x, m, k, 3)
	if e != nil {
		t.Fatal(e)
	}
	u := newRagged(s)
	const infinite = 1 << 28
	a := axisChoice{score: infinite}
	for q := 2; q < m; q++ {
		z := u.tryWidth(axisChoice{score: infinite}, shapeForWidth(m, q), false)
		z.score -= 8 * (q + (m+q-1)/q)
		if z.better(a) {
			a = z
		}
	}
	b := literalWithWork(x, m, k, 3, 0)
	var best axisChoice
	for _, f := range []InsideFormat{InsideRows, InsideDigits, InsideEither} {
		use := f == InsideDigits || f == InsideEither && (b.score < a.score || b.score == a.score && b.errors < a.errors)
		best = a
		if use {
			best = b
		}
		z := insideSearch(x, u, infinite, f)
		if z == nil || z.HasDigits() != use || z.Span() != best.q || z.Bytes() != best.score || z.WorkLen4() != 0 || z.Corrections() != best.errors || use != (z.p.data[0]&0x80 != 0) {
			t.Fatal("left search", m, k, f, best, z)
		}
		if insideSearch(x, u, best.score, f) != nil {
			t.Fatal("fallback tie", m, k, f)
		}
		if !products {
			continue
		}
		expectColumnProduct(t, z, m, k, z.p.data, x)
		p, err := PackInside(x, m, k, f)
		limit := (m + 2048) * ((k + 7) / 8)
		if d >= 0 {
			limit = d * m
		}
		if err != nil || p.Encoded() != (best.score < limit) {
			t.Fatal("fallback", m, k, err)
		}
		expectColumnProduct(t, p, m, k, p.p.data, x)
	}
}

func TestInsideOptima(t *testing.T) {
	n := 0
	for m := 3; m <= 10; m++ {
		x := make([]int8, m)
		for mask := 0; mask < 1<<m; mask++ {
			for i := range x {
				x[i] = int8((mask >> i) & 1)
			}
			insideRef(t, x, m, 1, false)
			n++
		}
	}
	rng := rand.New(rand.NewPCG(20261227, 1805))
	for i := range 80 {
		m, k := 3+i, 1+rng.IntN(11)
		if i%7 == 0 {
			k = 128
		}
		x := make([]int8, m*k)
		for j := range x {
			v := rng.IntN(2)
			if i%3 == 0 {
				v = (j / k / (1 + j%k%4)) % 2
			}
			if i%3 == 1 {
				v = rng.IntN(15) / 14
			}
			x[j] = int8(v)
		}
		insideRef(t, x, m, k, true)
	}
	t.Log(n, "columns, 80 random panels, all three formats")
}

func TestInsideLimits(t *testing.T) {
	for _, m := range []int{1, 2, 3, 4} {
		x := make([]int8, m)
		p, e := PackInside(x, m, 1, InsideEither)
		if e != nil || p.Encoded() || p.Corrections() != 0 {
			t.Fatal(m, e)
		}
		expectColumnProduct(t, p, m, 1, nil, x)
	}
	if _, e := PackInside([]int8{-1}, 1, 1, InsideEither); e != ErrShape {
		t.Fatal(e)
	}
	if _, e := PackInside(nil, 65536, 1, InsideEither); e != ErrShape {
		t.Fatal(e)
	}
	if _, e := PackInside([]int8{1}, 1, 1, 0); e != ErrShape {
		t.Fatal(e)
	}
	var z *InsidePlan
	if z.Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
}
