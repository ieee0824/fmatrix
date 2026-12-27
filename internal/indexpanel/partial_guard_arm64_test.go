//go:build !armprobe && !purego && (darwin || linux)

package indexpanel

import "testing"

func TestPartialEndOfPage(t *testing.T) {
	for _, m := range []int{1, 2, 3, 17, 129} {
		for mode := PartialFull16; mode <= PartialFull32; mode++ {
			t.Run("end", func(t *testing.T) {
				a, b := partialData(m, 128, uint64(m))
				p, e := PackPartial(a, m, 128, mode)
				if e != nil {
					t.Fatal(e)
				}
				p.rows = bounded(t, p.rows)
				w := bounded(t, make([]uint32, p.WorkLen4()))
				out := bounded(t, make([]int32, 4*m))
				partialCheck(t, p, bounded(t, b), w, out, partialReference(a, b, m, 128))
			})
		}
	}
}
