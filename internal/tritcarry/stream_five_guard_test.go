//go:build arm64 && (darwin || linux) && !purego

package tritcarry

import (
	"slices"
	"testing"
)

func TestStream87Guard(t *testing.T) {
	const k = 128
	left, right, dst := mmPage(t), mmPage(t), mmPage(t)
	for _, n := range []int{1, 2} {
		if !stream87Supported(n) {
			continue
		}
		for _, m := range []int{10, 30, 40, 50, 60, 70, 80, 110} {
			z, b, want := stream87Fixture(m, k, n)
			for _, last := range []bool{false, true} {
				a := mmEdge[int8](left, m/5*k, last)
				rhs := mmEdge[int8](right, n*k, last)
				out := mmEdge[int32](dst, n*m, last)
				copy(a, z[1:len(z)-1])
				copy(rhs, b[3:len(b)-1])
				for _, rows := range []int{10, 40} {
					clear(out)
					if !streamFive(out, a, rhs, m, k, n, rows, Half87) || !slices.Equal(out, want) {
						t.Fatal(m, n, last, rows)
					}
				}
			}
		}
	}
}
