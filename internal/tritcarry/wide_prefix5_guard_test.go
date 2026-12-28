//go:build arm64 && (darwin || linux) && !purego

package tritcarry

import "testing"

func TestWidePrefixGuard(t *testing.T) {
	src, dst := mmPage(t), mmPage(t)
	for _, shape := range [][2]int{{10, 128}, {10, 256}, {20, 128}, {30, 128}} {
		m, k := shape[0], shape[1]
		for _, ends := range []int{0, 1, 2, 3} {
			checkWidePrefix(t, mmEdge[int8](dst, m*k/5, ends&2 != 0), mmEdge[int8](src, m*k, ends&1 != 0), m, k)
		}
	}
}
