//go:build arm64 && (darwin || linux) && !purego

package tritcarry

import "testing"

func TestStream28SGuard(t *testing.T) {
	codes, right, out := mmPage(t), mmPage(t), mmPage(t)
	for _, last := range []bool{false, true} {
		for _, m := range []int{10, 20, 30, 40, 50, 60, 70, 80} {
			for _, n := range []int{1, 2} {
				const k = 128
				check28S(t, mmEdge[int32](out, m*n, last), mmEdge[int8](codes, m*k/5, last),
					mmEdge[int8](right, k*n, last), m, k, n)
			}
		}
	}
}
