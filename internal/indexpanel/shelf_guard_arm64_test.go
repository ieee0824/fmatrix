//go:build !purego && !armprobe && (darwin || linux)

package indexpanel

import (
	"slices"
	"testing"
)

func TestShelfEndOfPage(t *testing.T) {
	for _, s := range [][2]int{{6, 3}, {9, 3}, {10, 4}, {12, 6}, {16, 8}, {22, 6}, {22, 10}, {22, 3}, {22, 11}} {
		n, a := s[0], s[1]
		b := bounded(t, make([]int8, 4*n))
		for j := range b {
			b[j] = int8(131*j + 127)
		}
		ref, _ := colexReference(n, a, b)
		out := bounded(t, make([]int32, len(ref)))
		for mode := ShelfFull; mode <= Shelf13; mode++ {
			p, e := NewShelf(n, a, mode)
			if e != nil {
				t.Fatal(s, mode, e)
			}
			p.low = bounded(t, p.low)
			p.high = bounded(t, p.high)
			if p.tape != nil {
				p.tape = bounded(t, p.tape)
			}
			w := bounded(t, make([]uint32, p.WorkLen4()))
			for j, v := range ref {
				out[j] = ^v
			}
			if p.Mul4(out, b, w) != nil || !slices.Equal(out, ref) {
				t.Fatal(s, mode)
			}
		}
	}
}
