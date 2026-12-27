//go:build !armprobe && !purego && (darwin || linux)

package indexpanel

import (
	"slices"
	"testing"
)

func TestMaskStreamEndOfPage(t *testing.T) {
	for _, n := range []int{28, 32} {
		for _, m := range []int{7, 8, 9, 15, 16, 17, 31, 32, 33, 65} {
			for _, compact := range []bool{false, true} {
				for g := 3; g <= 5; g++ {
					t.Run("guard", func(t *testing.T) {
						cols := bounded(t, streamTestColumns(n, m))
						p, err := PackMaskStream(cols, m, 128, 16, g, compact)
						if err != nil {
							t.Fatal(err)
						}
						p.data = bounded(t, p.data)
						p.tables.mask.positions = bounded(t, p.tables.mask.positions)
						w := bounded(t, make([]uint32, p.WorkLen4()))
						b := bounded(t, windowRight(m))
						dst := bounded(t, make([]int32, m*4))
						if err := p.Mul4(dst, b, w); err != nil {
							t.Fatal(err)
						}
						want := make([]int32, 4*m)
						for i, x := range cols {
							for c := range 4 {
								want[i/16*4+c] += int32(b[4*int(x)+c])
							}
						}
						if !slices.Equal(dst, want) {
							t.Fatal(n, m, g, compact)
						}
					})
				}
			}
		}
	}
}
