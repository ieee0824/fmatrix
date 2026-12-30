//go:build arm64 && (darwin || linux) && !purego

package tritcarry

import "testing"

func TestRepair28VectorGuard(t *testing.T) {
	source, target := mmPage(t), mmPage(t)
	for _, end := range []bool{false, true} {
		for n := 64; n <= len(source); n += 64 {
			z := mmEdge[int8](source, n, end)
			w := mmEdge[uint64](target, n/64, end)
			clear(z)
			z[0], z[n-1] = 33, -64
			repair28Masks(z, w)
			for j, x := range w {
				var want uint64
				if j == 0 {
					want |= 1
				}
				if j == len(w)-1 {
					want |= 1 << 63
				}
				if x != want {
					t.Fatal(n, end, j, x, want)
				}
			}
		}
	}
}
