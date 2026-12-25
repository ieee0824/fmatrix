//go:build chainbench && !purego && (darwin || linux)

package blockdot

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestFlexGuardedFast(t *testing.T) {
	rng := rand.New(rand.NewPCG(90078, 33))
	for _, k := range []int{1, 3, 4, 5, 7, 8, 9, 11, 15, 16, 17, 20, 33, 37, 128, 511, 65535, 65536, 65537, 131071} {
		t.Run(fmt.Sprintf("k%d", k), func(t *testing.T) {
			const m = 8
			a, b := make([]int8, m*k), make([]int8, 4*k)
			for j := range k {
				a[j] = -128
				a[k+j] = 127
				if j%4 != 3 {
					a[2*k+j] = -127
				}
				if j%8 == 2 {
					a[3*k+j] = int8(rng.Uint32())
				}
				if j%11 >= 3 && j%11 <= 7 {
					a[4*k+j] = 127
				}
				if rng.IntN(2) == 0 {
					a[5*k+j] = int8(rng.Uint32())
				}
				if j >= k-4 {
					a[7*k+j] = int8(7*j + 1)
				}
				for d := range 4 {
					b[j*4+d] = int8(rng.Uint32())
				}
			}
			want := modalWant(a, b, m, k)
			b = zipBounded(t, b)
			for _, rule := range []FlexSpanRule{FlexSingles, FlexFixed4, FlexFree4, FlexFreeRun} {
				q, err := PackFlexSpan4(a, m, k, rule)
				if err != nil {
					t.Fatal(err)
				}
				q.desc = zipBounded(t, q.desc)
				q.spans = zipBounded(t, q.spans)
				q.quads = zipBounded(t, q.quads)
				q.cols = zipBounded(t, q.cols)
				q.vals = zipBounded(t, q.vals)
				y := zipBounded(t, make([]int32, m*4))
				for i, v := range want {
					y[i] = ^v
				}
				if q.Mul4(y, b, nil) != nil || !slices.Equal(y, want) {
					t.Fatal("guard", rule, y, want)
				}
				if testing.AllocsPerRun(3, func() {
					if q.Mul4(y, b, nil) != nil {
						panic("multiplication")
					}
				}) != 0 {
					t.Fatal("allocation")
				}
			}
		})
	}
}
