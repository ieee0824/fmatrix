//go:build arm64 && (darwin || linux) && !purego

package tritcarry

import "testing"

func TestNineWideGuardPages(t *testing.T) {
	const m, k = 36, 256
	out, z, w := mmPage(t), mmPage(t), mmPage(t)
	for _, end := range []bool{false, true} {
		checkNineWideOneHot(t, mmEdge[int32](out, 4*m, end), mmEdge[int8](z, 4*k*(m/18), end), mmEdge[int8](w, 4*k, end), m, k)
	}
}
