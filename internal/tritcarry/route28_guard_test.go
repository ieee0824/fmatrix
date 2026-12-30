//go:build arm64 && (darwin || linux) && !purego

package tritcarry

import (
	"slices"
	"testing"
)

func TestRoute28Guard(t *testing.T) {
	codes, indices, right, out := mmPage(t), mmPage(t), mmPage(t), mmPage(t)
	const k = 128
	for _, last := range []bool{false, true} {
		for groups := 2; groups <= 16; groups++ {
			m := 10 * groups
			a := linear28Input(m, k, func(i int) bool { return i%2 == 0 })
			p, err := PackColumns(a, m, k, Lookup28, false)
			if err != nil {
				t.Fatal(err)
			}
			z := mmEdge[int8](codes, 2*k*groups, last)
			copy(z, p.core.data)
			p.core.data = z
			w, err := p.CheckLinear28()
			if err != nil {
				t.Fatal(err)
			}
			r, err := w.Route(false)
			if err != nil {
				t.Fatal(err)
			}
			order := mmEdge[uint16](indices, len(r.order), last)
			copy(order, r.order)
			r.order = order
			for _, n := range []int{1, 2} {
				b := mmEdge[int8](right, n*k, last)
				for i := range b {
					b[i] = int8(i*79 + 128)
				}
				y := mmEdge[int32](out, m*n, last)
				want := streamReference(a, b, m, k, n)
				for _, fn := range []func([]int32, []int8, int) error{r.Mul, r.MulLookup} {
					clear(y)
					if err := fn(y, b, n); err != nil || !slices.Equal(y, want) {
						t.Fatal(m, n, last, err)
					}
				}
			}
		}
	}
}
