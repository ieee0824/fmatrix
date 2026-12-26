//go:build !armprobe && !purego && (darwin || linux)

package indexpanel

import (
	"slices"
	"testing"
)

// Failing to stop at the last pair or reading more than one coefficient
// vector past the final window must fault. Guard both odd and even cases.
func TestRoundedEndOfPage(t *testing.T) {
	for _, n := range []int{28, 32} {
		for g := 3; g <= 5; g++ {
			for mode := Linear8; mode <= Ring8; mode++ {
				for _, m := range []int{2, 3, 66, 257} {
					t.Run("guard", func(t *testing.T) {
						cols := bounded(t, streamTestColumns(n, m))
						p, err := PackRounded(cols, m, 128, 16, g, mode)
						if err != nil {
							t.Fatal(err)
						}
						p.mask.words = bounded(t, p.mask.words)
						p.mask.positions = bounded(t, p.mask.positions)
						if mode != Linear8 {
							p.coeff = bounded(t, p.coeff)
						}
						b := bounded(t, windowRight(n+g+m))
						w := bounded(t, make([]uint32, p.WorkLen4()))
						dst := bounded(t, make([]int32, m*4))
						if err := p.Mul4(dst, b, w); err != nil {
							t.Fatal(err)
						}
						ref := make([]int32, m*4)
						for i, x := range cols {
							for c := range 4 {
								ref[i/16*4+c] += int32(b[4*int(x)+c])
							}
						}
						if !slices.Equal(dst, ref) {
							t.Fatal(n, g, mode, m)
						}
						if mode >= Twin8 {
							// Exercise the base NEON fallback even on RDM-capable CPUs.
							id := 6*(int(mode)+2) + g - 3
							if n == 32 {
								id += 3
							}
							clear(dst)
							roundedRows(&dst[0], &p.mask.words[0], &w[0], &p.coeff[0], id)
							if !slices.Equal(dst[:m/2*8], ref[:m/2*8]) {
								t.Fatal("fallback", n, g, mode, m)
							}
							if m&1 != 0 && !slices.Equal(dst[4*(m-1):], []int32{0, 0, 0, 0}) {
								t.Fatal("touched partial pair")
							}
						}
					})
				}
			}
		}
	}
}
