//go:build arm64 && (darwin || linux) && !purego

package tritcarry

import "testing"

func TestShortMMGuard(t *testing.T) {
	z, w, dst := mmPage(t), mmPage(t), mmPage(t)
	for _, m := range []int{10, 20} {
		for _, n := range []int{4, 6, 8} {
			for _, end := range []bool{false, true} {
				const k = 256
				checkShortMM(t, mmEdge[int32](dst, m*n, end),
					mmEdge[int8](z, m*k/5, end), mmEdge[int8](w, k*n, end), m, k, n)
			}
		}
	}
}
