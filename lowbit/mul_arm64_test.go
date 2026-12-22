//go:build !purego

package lowbit

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestDotBounds(t *testing.T) {
	if !HasDot() {
		t.Skip("ASIMDDP unavailable")
	}
	rng := rand.New(rand.NewPCG(12722, 1818))
	for _, w := range []int{4, 8} {
		for _, k := range []int{1, 16, 17, 31, 32, 47, 63, 65, 137, 1023, 1024, 12289} {
			for _, n := range []int{1, 2, 3, 4, 7, 8, 9, 13} {
				m := 16 + rng.IntN(16)
				a, b := make([]int8, m*k), make([]int8, k*n)
				for i := range a {
					a[i] = int8(rng.IntN(1<<w) - (1 << (w - 1)))
				}
				for i := range b {
					b[i] = int8(rng.Uint32())
				}
				p, _ := PackLeft(a, m, k, w)
				x, _ := PackRight(b, k, n, 8)
				all := make([]int32, m*n+7)
				for i := range all {
					all[i] = -11223344
				}
				got := all[3 : 3+m*n]
				want := make([]int32, m*n)
				p.portable(want, x, 0)
				if err := p.Mul(got, x); err != nil || !slices.Equal(got, want) {
					t.Fatal(err, w, m, k, n)
				}
				if n == 1 {
					clear(got)
					if err := p.MulVec(got, b); err != nil || !slices.Equal(got, want) {
						t.Fatal("fresh", err, w, m, k, n)
					}
				}
				for _, v := range append(all[:3:3], all[m*n+3:]...) {
					if v != -11223344 {
						t.Fatal("guard", w, m, k, n)
					}
				}
			}
		}
	}
}
