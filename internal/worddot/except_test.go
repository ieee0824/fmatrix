package worddot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestOneDeletionMatchesRepack(t *testing.T) {
	r := rand.New(rand.NewPCG(9942, 90))
	checks := 0
	for _, w := range []int{1, 2, 4} {
		for _, k := range []int{7, 8, 15, 32, 65, 257} {
			for _, m := range []int{2, 5, 27} {
				const n = 4
				a, x := sample(w, m, k, n)
				for i := range a {
					a[i] = int8(r.IntN(1<<w) - 1<<(w-1))
				}
				for i := range x {
					x[i] = int8(r.IntN(21) - 10)
				}
				q := min(32, PanelLen(w))
				p, err := PackExcept(a, m, k, w, q)
				if err != nil {
					t.Fatal(err)
				}
				width := 1<<w + 1
				if p.Bytes() != m*((k+7)/8)*w+(2*m+4+width-2+6*width)*((k+q-1)/q) {
					t.Fatal("bytes", p.Bytes())
				}
				possible := make([]bool, len(p.limits))
				for i := range m {
					y := append(slices.Clone(a[:i*k]), a[(i+1)*k:]...)
					b, err := PackLevels(y, m-1, k, w, q)
					if err != nil {
						t.Fatal(err)
					}
					for panel := range p.limits {
						start := panel * q
						stop := min(start+q, k)
						lo, hi := panel*width, (panel+1)*width
						var buf [15]byte
						got := without(p.rule(panel), buf[:width-2], p.winner[lo:hi], p.next[lo:hi], int32(i+1))
						want := b.rule(panel)
						if got.budget != want.budget || !slices.Equal(got.levels, want.levels) {
							t.Fatal("deletion", w, k, m, i, got, want)
						}
						_, hit := b.fourBounds(x, 4, 0, start, stop, Budget)
						possible[panel] = possible[panel] || hit
						checks++
					}
				}
				for panel, allowed := range possible {
					start := panel * q
					f, ok := p.fourBounds(x, 4, 0, start, min(start+q, k), Budget)
					if ok != allowed {
						t.Fatal("search", m, k, w, panel, f, allowed)
					}
				}
				dst := make([]int32, m*n)
				stats, err := p.MulFour(dst, x, n, Budget, make([]uint32, p.WorkLen(8)))
				if err != nil || !slices.Equal(dst, dense(a, x, m, k, n)) {
					t.Fatal(m, k, w, err, stats)
				}
			}
		}
	}
	t.Log("deletions checked", checks)
}

func TestExceptionalRow(t *testing.T) {
	const m, k, n = 37, 79, 9
	for _, w := range []int{1, 2, 4} {
		a, x := sample(w, m, k, n)
		clear(a)
		q := 32
		for start := 0; start < k; start += q {
			// Change the exceptional row at every panel boundary.
			i := (start / q * 13) % m
			for t := start; t < min(start+q, k); t++ {
				v := int8(-1 << (w - 1))
				if w != 1 && t%2 != 0 {
					v = -v - 1
				}
				a[i*k+t] = v
			}
		}
		for t := range k {
			for j := range n {
				if (t+j)%2 == 0 {
					x[t*n+j] = -128
				} else {
					x[t*n+j] = 127
				}
			}
		}
		p, err := PackExcept(a, m, k, w, q)
		if err != nil {
			t.Fatal(err)
		}
		work := make([]uint32, p.WorkLen(8))
		dst := make([]int32, m*n)
		for i := range dst {
			dst[i] = 255
		}
		want := dense(a, x, m, k, n)
		stats, err := p.MulFour(dst, x, n, Budget, work)
		if err != nil || stats.Exceptions != 6 || stats.Split != 0 || !slices.Equal(want, dst) {
			t.Fatal("direct row", w, err, stats)
		}
		if testing.AllocsPerRun(10, func() {
			if _, err := p.MulFour(dst, x, n, Budget, work); err != nil {
				panic("guard")
			}
		}) != 0 {
			t.Fatal("heap")
		}
		// Tied maxima: dropping a single owner cannot change a bound.
		copy(a[k:k+q], a[:q])
		p, err = PackExcept(a, m, k, w, q)
		if err != nil {
			t.Fatal(err)
		}
		stats, err = p.MulFour(dst, x, n, Budget, work)
		if err != nil || stats.Split != 2 || stats.Exceptions != 4 || !slices.Equal(dst, dense(a, x, m, k, n)) {
			t.Fatal("tied", w, err, stats)
		}
	}
}
