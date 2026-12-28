//go:build darwin || linux

package tritspan

import (
	"slices"
	"testing"
)

func TestWidePages(t *testing.T) {
	left, raw, warm, out := guardedPage(t), guardedPage(t), guardedPage(t), guardedPage(t)
	const k = 128
	for _, end := range []bool{true, false} {
		for m := 1; m <= 33; m++ {
			a := make([]int8, m*k)
			for i := range a {
				a[i] = int8((i*101+i/11)%3) - 1
			}
			p := &Plan{data: onEdge[int8](left, m*k/4, end), m: m, k: k}
			if !packGo(p.data, a, m, k) {
				t.Fatal("left")
			}
			for _, n := range []int{6, 8} {
				b := onEdge[int8](raw, k*n, end)
				w := onEdge[int8](warm, k*n, end)
				dst := onEdge[int32](out, m*n, end)
				for i := range b {
					b[i] = int8(i*107 + 13*i/9)
				}
				want := wideExpected(a, b, m, k, n)
				if err := p.MulWide(dst, b, w, n); err != nil || !slices.Equal(dst, want) {
					t.Fatalf("m=%d n=%d end=%v err=%v", m, n, end, err)
				}
			}
		}
	}
}
