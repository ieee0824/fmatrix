package bilevel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestGrouped(t *testing.T) {
	rng := rand.New(rand.NewPCG(1287, 569))
	for k := range 2050 {
		a, b := make([]uint32, k), make([]uint32, k)
		for i := range k {
			a[i], b[i] = rng.Uint32(), rng.Uint32()
			if k%4 == 0 {
				a[i], b[i] = ^uint32(0), ^uint32(0)
			}
		}
		if n, want := grouped(a, b), cardinality(a, b); n != want {
			t.Fatal(k, n, want)
		}
	}
	for _, k := range []int{1, 7, 24, 64, 497, 512, 513, 1024, 65537} {
		a, b := make([]int32, 7*k), make([]int32, 13*k)
		for _, v := range [][]int32{a, b} {
			for i := range v {
				v[i] = 17 - 51*rng.Int32N(2)
			}
		}
		l, _ := Pack(a, k, true, false)
		r, _ := Pack(b, k, false, false)
		x, ex := PackWords(a, k, true)
		y, ey := PackWords(b, k, false)
		if ex != nil || ey != nil || !slices.Equal(l.signals, x.signals) || !slices.Equal(l.data, x.data) ||
			!slices.Equal(r.signals, y.signals) || !slices.Equal(r.data, y.data) {
			t.Fatal(k, ex, ey)
		}
		dst, want := make([]int64, 7*13), make([]int64, 7*13)
		Mul(want, l, r)
		MulGrouped(dst, x, y)
		if !slices.Equal(dst, want) {
			t.Fatal(k)
		}
	}
}
