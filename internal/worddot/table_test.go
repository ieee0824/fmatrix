package worddot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func dense(a, x []int8, m, k, n int) []int32 {
	dst := make([]int32, m*n)
	for i := range m {
		for t := range k {
			for j := range n {
				dst[i*n+j] += int32(a[i*k+t]) * int32(x[t*n+j])
			}
		}
	}
	return dst
}

func sample(w, m, k, n int) ([]int8, []int8) {
	r := rand.New(rand.NewPCG(uint64(m*n+k), uint64(w+71)))
	a, x := make([]int8, m*k), make([]int8, k*n)
	for i := range a {
		a[i] = int8(r.IntN(1<<w) - 1<<(w-1))
	}
	for i := range x {
		x[i] = int8(r.IntN(256) - 128)
	}
	// An endpoint row and column amid general signed data.
	for t := range k {
		a[t] = -1 << (w - 1)
		x[t*n] = -128
	}
	return a, x
}

func TestPlaneProducts(t *testing.T) {
	for _, w := range []int{1, 2, 4} {
		for _, k := range []int{1, 3, 4, 7, 8, 9, 15, 16, 31, 32, 33, 63, 127, 128, 129, 255, 256, 257, 321, 4099} {
			for _, n := range []int{1, 2, 3, 8, 13} {
				const m = 13
				a, x := sample(w, m, k, n)
				want := dense(a, x, m, k, n)
				l, err := Pack(a, m, k, w)
				if err != nil {
					t.Fatal(err)
				}
				for _, g := range []int{4, 8} {
					work := make([]uint32, l.WorkLen(g)+1)
					for i := range work {
						work[i] = 0xcafebabe
					}
					for _, lanes := range []int{1, 2} {
						out := make([]int32, m*n+2)
						for i := range out {
							out[i] = -179
						}
						err = l.Mul(out[1:m*n+1], x, n, g, lanes, work[:len(work)-1])
						if err != nil || !slices.Equal(out[1:m*n+1], want) || out[0] != -179 || out[m*n+1] != -179 || work[len(work)-1] != 0xcafebabe {
							t.Fatal(w, m, k, n, g, lanes, err)
						}
					}
				}
			}
		}
	}
}

func TestPlaneGuards(t *testing.T) {
	x := []int8{-1}
	l, err := Pack(x, 1, 1, 4)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]uint32, l.WorkLen(8))
	dst := []int32{458}
	if l.Mul(dst, x, 1, 8, 3, buf) != ErrLayout || l.Mul(dst, x, 1, 1, 2, buf) != ErrLayout ||
		l.Mul(dst, x, 1, 8, 1, buf[1:]) != ErrLayout || l.Mul(nil, x, 1, 8, 2, buf) != ErrShape ||
		l.Mul(dst, x, 3, 8, 2, buf) != ErrShape || dst[0] != 458 {
		t.Fatal(dst)
	}
	if testing.AllocsPerRun(10, func() {
		if l.Mul(dst, x, 1, 8, 2, buf) != nil {
			panic("unexpected failure")
		}
	}) != 0 {
		t.Fatal("allocation")
	}
}
