//go:build arm64 && (darwin || linux) && !purego

package tritcarry

import (
	"slices"
	"testing"
)

func TestLinear28Guard(t *testing.T) {
	codes, right, out := mmPage(t), mmPage(t), mmPage(t)
	for _, last := range []bool{false, true} {
		for _, m := range []int{10, 20, 30, 40, 50, 60, 70, 80} {
			const k = 128
			a := linear28Input(m, k, func(int) bool { return false })
			p, err := PackColumns(a, m, k, Lookup28, false)
			if err != nil {
				t.Fatal(err)
			}
			z := mmEdge[int8](codes, m*k/5, last)
			copy(z, p.core.data)
			for _, n := range []int{1, 2} {
				b := mmEdge[int8](right, k*n, last)
				y := mmEdge[int32](out, m*n, last)
				for i := range b {
					b[i] = int8(i*91 + 128)
				}
				if !linear28Stream(y, z, b, m, k, n) {
					continue
				}
				if !slices.Equal(y, streamReference(a, b, m, k, n)) {
					t.Fatal(m, n, last)
				}
			}
		}
	}
}
