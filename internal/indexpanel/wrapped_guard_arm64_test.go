//go:build !armprobe && !purego && (darwin || linux)

package indexpanel

import (
	"slices"
	"testing"
)

func TestWrappedEndOfPage(t *testing.T) {
	for _, n := range []int{28, 32} {
		for g := 3; g <= 5; g++ {
			for _, mode := range []bool{false, true} {
				t.Run("last-index", func(t *testing.T) {
					cols := bounded(t, allUnionIndices(t, n))
					m := len(cols) / 16
					p, err := PackWrapped(cols, m, 128, 16, g, mode)
					if err != nil {
						t.Fatal(err)
					}
					p.pivot.mask.words = bounded(t, p.pivot.mask.words)
					p.pivot.mask.positions = bounded(t, p.pivot.mask.positions)
					b := bounded(t, windowRight(n+g))
					w := bounded(t, make([]uint32, p.WorkLen4()))
					out := bounded(t, make([]int32, 4*m))
					if err := p.Mul4(out, b, w); err != nil {
						t.Fatal(err)
					}
					want := make([]int32, 4*m)
					for i, v := range cols {
						for c := range 4 {
							want[i/16*4+c] += int32(b[4*int(v)+c])
						}
					}
					if !slices.Equal(out, want) {
						t.Fatal(n, g, mode)
					}
				})
			}
		}
	}
}
