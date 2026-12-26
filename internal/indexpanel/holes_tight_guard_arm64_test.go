//go:build !armprobe && !purego && (darwin || linux)

package indexpanel

import (
	"slices"
	"testing"
)

// Use the most distant valid addresses in the right array on every
// row. Every tail length and a full final 8-row group meet a guard.
func TestTightHolesBoundary(t *testing.T) {
	cols := allHoleSupports(22)
	for _, w := range []int{19, 20, 24} {
		plan, err := PackTightHoles(cols, len(cols)/16, 256, w)
		if err != nil {
			t.Fatal(err)
		}
		plan.h.recipes = bounded(t, plan.h.recipes)
		plan.h.active = bounded(t, plan.h.active)
		for n := 1; n <= 17; n++ {
			t.Run("data", func(t *testing.T) {
				p := *plan
				p.h.m = n
				p.h.data = bounded(t, make([]byte, (n*w+7)/8))
				for i := 0; i < n; i++ {
					for j := 0; j < 10; j++ {
						pos := i*w + w/2 + j
						p.h.data[pos>>3] |= byte((uint16(855)>>j)&1) << (pos & 7)
					}
				}
				b := bounded(t, make([]int8, 1024))
				for i := range b {
					b[i] = int8(i*11 + i/5)
				}
				var ref [4]int32
				missing := holeRecipeMask(plan.h.recipes[0]) | holeRecipeMask(plan.h.recipes[855])
				// Repeated points are permissible in this artificial
				// boundary pair, so compute each subtraction separately.
				for i, x := range p.h.active {
					times := 1 - int(holeRecipeMask(plan.h.recipes[0])>>i&1) - int(holeRecipeMask(plan.h.recipes[855])>>i&1)
					for j := range 4 {
						ref[j] += int32(times) * int32(b[4*int(x)+j])
					}
				}
				for _, q := range []*TightHoles{&p, p.Digits()} {
					dst := bounded(t, make([]int32, 4*n))
					work := bounded(t, make([]uint32, q.WorkLen4()))
					if q.Mul4(dst, b, work) != nil {
						t.Fatal("shape")
					}
					for i := 0; i < n; i++ {
						if !slices.Equal(dst[i*4:4*i+4], ref[:]) {
							t.Fatal(w, n, i, missing, q.h.six)
						}
					}
				}
			})
		}
	}
}
