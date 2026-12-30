package factorgrid

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestCenterBoundary(t *testing.T) {
	rng := rand.New(rand.NewPCG(18, 31))
	counts := [2]int{}
	for trial := range 240 {
		f := make([]int64, 65)
		for i := range f {
			f[i] = int64(rng.Uint64())
		}
		c, d := 28, 64
		if trial%3 == 0 {
			c = 0
		}
		o := makeCenterDelta(c, d, f)
		radius := 1 << (1 + rng.IntN(5))
		h := rng.IntN(16)
		neg := rng.IntN(h + 1)
		u, v := rng.IntN(17)-8, rng.IntN(17)-8
		// A mix of full, sparse and incomplete interiors and both tails.
		ids := func(origin int) []centerCell {
			var z []centerCell
			for _, i := range rng.Perm(2*radius + 5) {
				if trial%2 == 0 || rng.IntN(10) < 3 {
					z = append(z, centerCell{offset: origin + i - 2 - radius})
				}
			}
			return z
		}
		rows, cols := ids(u), ids(v)
		if min(len(rows), len(cols)) == 0 {
			continue
		}
		b := linearBuilder{inputs: len(cols), limit: 1000000}
		for i := range cols {
			cols[i].value = wire(i + 1)
		}
		roots := make([]wire, len(rows))
		m, n := len(rows), len(cols)
		mat := make([]int64, m*n)
		for i, r := range rows {
			if i%3 == 0 {
				rows[i].value = wire(1)
				mat[i*n] = 1
			}
			for j, s := range cols {
				mat[i*n+j] += o.term(h, neg, r.offset+s.offset)
			}
		}
		used := o.boundary(&b, rows, cols, h, neg, u, v, radius)
		if used {
			counts[1]++
		} else {
			counts[0]++
		}
		for i, r := range rows {
			roots[i] = r.value
		}
		p, ok := b.finish(roots)
		if !ok {
			t.Fatal("size", trial)
		}
		for _, tr := range []bool{false, true} {
			l, r := m, n
			if tr {
				l, r = r, l
			}
			x, y := make([]int64, 3*r), make([]int64, 3*l)
			for i := range x {
				x[i] = int64(rng.Uint64())
			}
			want := reference(mat, x, m, n, 3, tr)
			if err := p.apply(y, x, 3, make([]int64, p.work), tr); err != nil || !slices.Equal(y, want) {
				t.Fatal(trial, used, tr, radius, h, neg, u, v, err)
			}
		}
	}
	if min(counts[0], counts[1]) < 50 {
		t.Fatal(counts)
	}
	t.Log("direct, recursive", counts)
}

func TestCenterHankelPrices(t *testing.T) {
	n, price := 1, 1
	rng := rand.New(rand.NewPCG(176, 5))
	for n <= 128 {
		x, y, g := make([]wire, n), make([]wire, n), make([]int64, 2*n-1)
		for i := range x {
			x[i] = wire(1 + i)
		}
		for i := range g {
			g[i] = int64(rng.Uint64())
		}
		b := linearBuilder{inputs: n, limit: price * 4}
		centerHankel(&b, y, g, x)
		p, ok := b.finish(y)
		if !ok || p.mult != price || p.adds != 3*(price-n) {
			t.Fatal(n, price, p.mult, p.adds, ok)
		}
		n *= 2
		price *= 3
	}
}
