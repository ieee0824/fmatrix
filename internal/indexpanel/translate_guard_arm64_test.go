//go:build !purego && !armprobe && (darwin || linux)

package indexpanel

import (
	"slices"
	"testing"
)

func TestShiftEndOfPage(t *testing.T) {
	for _, m := range []int{1, 4, 7, 8, 9, 17, 66, 71, 129, 258, 1027} {
		const k = 128
		a := make([]int8, m*k)
		for i := range m {
			for j := range k {
				a[i*k+j] = int8((i % 31 >> (j % 5)) & 1)
				if j == 127 {
					a[i*k+j] = int8(i % 2)
				}
			}
		}
		b := bounded(t, make([]int8, 4*k))
		for i := range b {
			b[i] = int8(128 + 197*i)
		}
		dst := bounded(t, make([]int32, 4*m))
		ref := make([]int32, len(dst))
		for mode := TranslateLiteral; mode <= TranslatePrefix; mode++ {
			p, e := PackTranslated(a, m, k, mode)
			if e != nil {
				t.Fatal(e)
			}
			p.code = bounded(t, p.code)
			if p.MulGo4(ref, b, nil) != nil {
				t.Fatal(mode)
			}
			for j, y := range ref {
				dst[j] = ^y
			}
			if p.Mul4(dst, b, nil) != nil || !slices.Equal(dst, ref) {
				t.Fatal(m, mode)
			}
			if testing.AllocsPerRun(5, func() { _ = p.Mul4(dst, b, nil) }) != 0 {
				t.Fatal("allocation during product")
			}
		}
	}
}
