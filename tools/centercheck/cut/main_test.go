package main

import (
	"slices"
	"testing"
)

func TestSmallCut(t *testing.T) {
	family := func(code int) []uint64 {
		var z []uint64
		for i := range 4 {
			if code>>i&1 != 0 {
				z = append(z, uint64(i))
			}
		}
		return z
	}
	order := natural()
	count := 0
	for i := 1; i < 16; i++ {
		for j := 1; j < 16; j++ {
			for p := range 4 {
				for q := range 4 {
					e := Example{Rows: family(i), Cols: family(j), P: uint64(p), Q: uint64(q),
						F: []int64{-1 << 63, -6, 1<<63 - 1}}
					e.Input = []int64{1, -1, 1<<63 - 1, 17}[:len(e.Cols)]
					x := labels(e.Rows, e.P, e.Q, order)
					y := labels(e.Cols, e.Q, e.P, order)
					want := Dense(e)
					tab, _ := Prepare(e)
					prior := int64(len(x) * (2*len(y) - 1))
					for _, mode := range []int{star, binary} {
						b, a := builder{mode: mode, prune: true}, builder{mode: mode}
						z := a.plan(x, y, ^uint64(0), 1<<62)
						n := b.plan(x, y, ^uint64(0), 1<<62)
						f := execution{tab: tab, diff: e.P ^ e.Q, c: pop(e.P & e.Q)}
						got := f.eval(n, e.Input, 0, 0)
						price := int64(len(y)) + n.extra
						if n.extra != z.extra || n.mul != z.mul || f.muls != n.mul || price > prior ||
							price != f.adds+f.muls || !slices.Equal(got, want) {
							t.Fatal(i, j, p, q, mode, price, prior, n, z, got, want)
						}
						prior = price
					}
					count++
				}
			}
		}
	}
	if count != 3600 {
		t.Fatal(count)
	}
}
