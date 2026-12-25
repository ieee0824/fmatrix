//go:build chainbench || armprobe

package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestRowRouteCompactTags(t *testing.T) {
	count := 0
	for c := 0; c <= 512; c++ {
		for l := 0; l <= 14 && c+l <= 512; l++ {
			for _, n := range []int{0, 1, 7, 8, 63, 120, 4096 - 8*(c+l)} {
				if n+8*(c+l) > 4096 {
					continue
				}
				for _, flip := range []bool{false, true} {
					q := routeSegment{near: c, far: l, raw: n, flip: flip}
					x := q.compactTag()
					if x>>26 != 0 || expandRoute(x|0xfc000000) != q.tag() {
						t.Fatal(q, x)
					}
					count++
				}
			}
		}
	}
	if count < 100000 {
		t.Fatal(count)
	}
}

func TestRowRouteCompactTraversal(t *testing.T) {
	const m = 6
	edges := [m]int{}
	count := 0
	var visit func(int)
	visit = func(i int) {
		if i < m {
			for j := -1; j < m; j++ {
				if j == i {
					continue
				}
				edges[i] = j
				visit(i + 1)
			}
			return
		}
		var tags [m]uint32
		var got, want [4 * m]int32
		for i, u := range edges {
			for j, depth := u, 0; j >= 0; j, depth = edges[j], depth+1 {
				if depth >= m {
					return
				}
			}
			if u >= 0 {
				tags[i] |= uint32(u-i) << 28
				if u > i {
					tags[u] |= routeLower
				} else {
					tags[u] |= routeUpper
				}
			}
			for d := range 4 {
				value := func(h int) int32 {
					if h < 0 {
						return 0
					}
					return int32(h*731 - 1234 + d*9)
				}
				got[4*i+d] = value(i) - value(u)
				want[4*i+d] = value(i)
			}
		}
		delta := got
		restoreRoute(got[:], tags[:], m-1)
		if got != want {
			t.Fatal(edges, got, want)
		}
		subtractRoute(got[:], tags[:], m-1)
		if got != delta {
			t.Fatal("inverse", edges, got, delta)
		}
		count++
	}
	visit(0)
	if count != 16807 {
		t.Fatal("expected 7^5 rooted trees", count)
	}
}

func TestRowRouteCompactProducts(t *testing.T) {
	rng := rand.New(rand.NewPCG(701, 99))
	for trial := range 96 {
		n, k := 1+rng.IntN(20), 1+rng.IntN(257)
		if trial < 14 {
			n = 15
			k = []int{8192, 8193, 16384, 24585, 131071, 128, 3}[trial%7]
		}
		a, b := make([]int8, n*k), make([]int8, k*4)
		for j := range k {
			base := int8(rng.Uint32())
			if trial == 0 {
				base = -128
			}
			for i := range n {
				val := base
				if trial > 0 && rng.IntN(4) == 0 {
					val = int8(rng.Uint32())
				}
				a[i*k+j] = val
			}
		}
		for j := range b {
			b[j] = int8(rng.Uint32())
		}
		if trial == 4 {
			for i := range a {
				a[i] = -128
			}
			for i := range b {
				b[i] = -128
			}
		}
		want := oracle4(a, b, n, k)
		for _, objective := range []int{RowRouteBytes, RowRouteHamming} {
			radius := trial % 8
			q, err := PackCompactRoute4(a, n, k, radius, objective)
			if err != nil {
				t.Fatal(err)
			}
			if q.Bytes() != 4*(n*((k+8191)/8192)+q.Stats().TreeWords) || q.Records() != q.Stats().TreePairs ||
				k <= 8192 && q.WorkLen4() != 0 {
				t.Fatal("size", trial, q.Stats())
			}
			x := make([]int32, n*4+1)
			w := make([]uint32, q.WorkLen4()+1)
			for i := range x {
				x[i] = 333
			}
			for i := range w {
				w[i] = 0x44778899
			}
			if err := q.Mul4(x[:n*4], b, w[:len(w)-1]); err != nil || !slices.Equal(x[:n*4], want) ||
				x[n*4] != 333 || w[len(w)-1] != 0x44778899 {
				t.Fatal(trial, objective, q.Stats(), err)
			}
			if q.Mul4(x, b, w) != ErrShape || q.Mul4(x[:n*4], b[1:], w) != ErrShape ||
				len(w) > 1 && q.Mul4(x[:n*4], b, w[:len(w)-2]) != ErrShape {
				t.Fatal("shape")
			}
			if testing.AllocsPerRun(3, func() { _ = q.Mul4(x[:n*4], b, w) }) != 0 {
				t.Fatal("allocation")
			}
			for i := range want {
				x[i] = ^want[i]
			}
			if err := q.MulRebased4(x[:n*4], b); err != nil || !slices.Equal(x[:n*4], want) || x[n*4] != 333 {
				t.Fatal("rebase", trial, objective, err)
			}
			if q.MulRebased4(x, b) != ErrShape || q.MulRebased4(x[:n*4], b[1:]) != ErrShape {
				t.Fatal("rebase shape")
			}
			if testing.AllocsPerRun(3, func() { _ = q.MulRebased4(x[:n*4], b) }) != 0 {
				t.Fatal("rebase allocation")
			}
		}
	}
}
