//go:build darwin || linux

package tritspan

import (
	"slices"
	"testing"
)

func TestStreamPages(t *testing.T) {
	const k = 128
	left, raw, out := guardedPage(t), guardedPage(t), guardedPage(t)
	for _, end := range []bool{true, false} {
		for _, m := range []int{1, 2, 7, 8, 9, 15, 16, 17, 31, 32, 33, 47, 48, 49, 79, 80, 81, 95, 96, 97, 127} {
			a := make([]int8, m*k)
			for i := range a {
				a[i] = int8((i*5+i/23)%3) - 1
			}
			p := &Plan{data: onEdge[int8](left, m*k/4, end), m: m, k: k}
			if !packGo(p.data, a, m, k) {
				t.Fatal("left")
			}
			for _, n := range []int{1, 2} {
				b := onEdge[int8](raw, k*n, end)
				d := onEdge[int32](out, m*n, end)
				for i := range b {
					b[i] = int8(113*i - 128)
				}
				want := wideExpected(a, b, m, k, n)
				for _, rows := range []int{16, 48} {
					clear(d)
					if err := p.MulStream(d, b, n, rows); err != nil || !slices.Equal(d, want) {
						t.Fatalf("m=%d n=%d rows=%d end=%v err=%v", m, n, rows, end, err)
					}
				}
			}
		}
	}
}
