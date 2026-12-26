//go:build !purego && (darwin || linux) && !armprobe

package indexpanel

import (
	"slices"
	"testing"
)

func TestShapeEndProtection(t *testing.T) {
	cases := []*Shapes{shapeStream()}
	for s := range 8 {
		for _, n := range []int{1, 2, 3, 4, 5} {
			f := &Shapes{counts: make([]uint16, 8), starts: make([]uint16, n)}
			f.counts[s] = uint16(n)
			for i := range n {
				f.starts[i] = uint16(124 | (127-i)<<8)
			}
			f.slots = n * ([]int{1, 2, 2, 3, 2, 3, 3, 4}[s])
			cases = append(cases, f)
		}
	}
	for i, f := range cases {
		f.last = i%2 == 1
		b := bounded(t, make([]int8, 512))
		for j := range b {
			b[j] = int8(j*19 + j/37)
		}
		want := make([]uint32, f.WorkLen4())
		f.fill(want, b, false)
		f.starts = bounded(t, f.starts)
		f.counts = bounded(t, f.counts)
		w := bounded(t, make([]uint32, f.WorkLen4()))
		f.fill(w, b, true)
		if !slices.Equal(w, want) {
			t.Fatal("protected end", i)
		}
	}
}
