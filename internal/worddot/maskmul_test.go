package worddot

import (
	"slices"
	"testing"
)

func TestMaskProducts(t *testing.T) {
	for _, w := range []int{1, 2, 4} {
		for _, k := range []int{1, 3, 7, 8, 9, 31, 128, 129, 257, 258, 784, 1025, 4097} {
			for _, n := range []int{1, 2, 3, 4, 9} {
				const m = 9
				a, x := sample(w, m, k, n)
				clear(a[:k])
				for i := range k {
					a[k+i] = -1 << (w - 1)
					a[2*k+i] = -1
					a[3*k+i] = (1 << (w - 1)) - 1
					if w == 4 {
						a[4*k+i] = [...]int8{-8, -7, -6, 7}[i%4]
					}
					for j := range min(n, 2) {
						x[i*n+j] = [...]int8{-128, 127}[j]
					}
				}
				want := dense(a, x, m, k, n)
				for _, g := range []int{1, 4, 8} {
					for _, mini := range []bool{false, true} {
						p, err := PackMasks(a, m, k, w, g, mini)
						if err != nil {
							t.Fatal(err)
						}
						work := make([]uint32, p.WorkLen()+1)
						for i := range work {
							work[i] = 123
						}
						got := make([]int32, len(want)+1)
						for i := range got {
							got[i] = -44
						}
						err = p.Mul(got[:len(want):len(want)], x, n, work[:p.WorkLen():p.WorkLen()])
						if err != nil || !slices.Equal(want, got[:len(want)]) || got[len(want)] != -44 || work[p.WorkLen()] != 123 {
							t.Fatal(w, k, n, g, mini, err)
						}
					}
				}
			}
		}
	}
}

func TestMaskBoundary(t *testing.T) {
	// Every value of a 257-term unsigned sum is possible on each
	// side. The 258th unit of mass must start a second extraction.
	for _, k := range []int{257, 258} {
		a, x := sample(2, 2, k, 2)
		for i := range k {
			a[i], a[k+i] = -1, 1
			x[2*i], x[2*i+1] = -128, 127
		}
		p, err := PackMasks(a, 2, k, 2, 1, false)
		if err != nil || len(p.cuts) != 2*(k-256) {
			t.Fatal(k, err, p)
		}
		work, dst := make([]uint32, p.WorkLen()), make([]int32, 4)
		if testing.AllocsPerRun(20, func() {
			if p.Mul(dst, x, 2, work) != nil {
				panic("mul")
			}
		}) != 0 ||
			!slices.Equal(dst, dense(a, x, 2, k, 2)) {
			t.Fatal(dst)
		}
		if p.Mul(dst, x, 2, work[1:]) != ErrLayout || p.Mul(dst, x[1:], 2, work) != ErrShape || p.Mul(dst[1:], x, 2, work) != ErrShape {
			t.Fatal("shape")
		}
	}
}
