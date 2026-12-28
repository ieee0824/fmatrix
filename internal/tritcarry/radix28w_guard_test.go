//go:build arm64 && (darwin || linux) && !purego

package tritcarry

import "testing"

func TestRadix28WidePages(t *testing.T) {
	const m, k = 20, 256
	out, z, w := mmPage(t), mmPage(t), mmPage(t)
	for _, end := range []bool{false, true} {
		for _, n := range []int{4, 6, 8} {
			checkWide28Identity(t, mmEdge[int32](out, m*n, end), mmEdge[int8](z, m*k/5, end),
				mmEdge[int8](w, n*k, end), m, n)
		}
	}
}
