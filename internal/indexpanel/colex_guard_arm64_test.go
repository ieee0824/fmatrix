//go:build !purego && !armprobe && (darwin || linux)

package indexpanel

import (
	"slices"
	"testing"
)

func TestColexEndOfPage(t *testing.T) {
	for _, shape := range [][2]int{{2, 1}, {8, 4}, {9, 4}, {13, 6}, {22, 3}, {22, 11}} {
		n, a := shape[0], shape[1]
		if n == 22 && a == 11 && testing.Short() {
			continue
		}
		b := bounded(t, make([]int8, 4*n))
		for i := range b {
			b[i] = int8(128 + 197*i)
		}
		want, _ := colexReference(n, a, b)
		dst := bounded(t, make([]int32, len(want)))
		for kind := ColexPath; kind <= ColexLong; kind++ {
			p, e := NewColex(n, a, kind)
			if e != nil {
				t.Fatal(e)
			}
			if len(p.ops) > 0 {
				p.ops = bounded(t, p.ops)
			}
			if len(p.diffs) > 0 {
				p.diffs = bounded(t, p.diffs)
			}
			if len(p.lookup) > 0 {
				p.lookup = bounded(t, p.lookup)
			}
			if len(p.low) > 0 {
				p.low = bounded(t, p.low)
				p.high = bounded(t, p.high)
			}
			var w []uint32
			if size := p.WorkLen4(); size > 0 {
				w = bounded(t, make([]uint32, size))
			}
			for i, v := range want {
				dst[i] = ^v
			}
			if p.Mul4(dst, b, w) != nil || !slices.Equal(dst, want) {
				t.Fatal(shape, kind)
			}
		}
	}
}
