//go:build arm64 && (darwin || linux) && !purego

package tritcarry

import (
	"slices"
	"testing"

	"golang.org/x/sys/cpu"
)

func TestWideSixGuard(t *testing.T) {
	if !cpu.ARM64.HasI8MM {
		t.Skip("requires I8MM")
	}
	left, right, out := mmPage(t), mmPage(t), mmPage(t)
	for _, n := range []int{4, 6, 8} {
		for _, m := range []int{10, 20, 30} {
			const k = 256
			z, w, want := sixFixture(m, k, n)
			for _, last := range []bool{false, true} {
				a := mmEdge[int8](left, m/5*k, last)
				b := mmEdge[int8](right, n*k, last)
				y := mmEdge[int32](out, m*n, last)
				copy(a, z[1:len(z)-1])
				copy(b, w[3:len(w)-1])
				if !wideSix(y, a, b, m, k, n) || !slices.Equal(y, want) {
					t.Fatal(m, n, last)
				}
			}
		}
	}
}
