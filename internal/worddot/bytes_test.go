package worddot

import (
	"slices"
	"testing"
)

func TestBytes(t *testing.T) {
	const m = 15
	for _, w := range []int{1, 2, 4} {
		for _, k := range []int{1, 8, 31, 32, 33, 127, 128, 129, 255, 256, 257, 2049} {
			work := make([]uint32, min(PanelLen(w), k))
			for _, n := range []int{1, 2, 3, 4, 7, 8} {
				a, x := sample(w, m, k, n)
				want := dense(a, x, m, k, n)
				got := make([]int32, len(want))
				Bytes(got, a, x, m, k, n)
				if !slices.Equal(want, got) {
					t.Fatal("bytes", w, k, n)
				}
				clear(got)
				var scratch []int8
				if n > 2 {
					scratch = make([]int8, 2*k)
				}
				Unrolled(got, a, x, m, k, n, scratch)
				if !slices.Equal(want, got) {
					t.Fatal("unrolled", w, k, n)
				}
				for _, unroll := range []bool{false, true} {
					for i := range got {
						got[i] = 123456
					}
					BytePairs(got, a, x, m, k, n, w, work, unroll)
					if !slices.Equal(want, got) {
						t.Fatal("byte pairs", w, k, n, unroll)
					}
				}
			}
		}
	}
}
