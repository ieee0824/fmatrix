//go:build arm64 && (darwin || linux) && !purego

package tritcarry

import "testing"

func TestStreamSixGuard(t *testing.T) {
	codes, right, out := mmPage(t), mmPage(t), mmPage(t)
	for _, end := range []bool{false, true} {
		for _, m := range []int{10, 20, 30, 40, 50, 60, 70, 80} {
			for _, n := range []int{1, 2} {
				const k = 128
				checkStreamSix(t, mmEdge[int32](out, m*n, end), mmEdge[int8](codes, m*k/5, end), mmEdge[int8](right, k*n, end), m, k, n)
			}
		}
	}
}
