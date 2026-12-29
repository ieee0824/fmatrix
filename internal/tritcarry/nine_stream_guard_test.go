//go:build arm64 && (darwin || linux) && !purego

package tritcarry

import "testing"

func TestNineStreamGuard(t *testing.T) {
	codes, right, out := mmPage(t), mmPage(t), mmPage(t)
	for _, last := range []bool{false, true} {
		for _, m := range []int{18, 36, 54, 72, 90, 108, 126, 144} {
			for _, n := range []int{1, 2} {
				const k = 128
				checkNineStream(t, mmEdge[int32](out, m*n, last), mmEdge[int8](codes, m/9*2*k, last),
					mmEdge[int8](right, k*n, last), m, k, n)
			}
		}
	}
}
