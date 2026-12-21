//go:build !arm64 || purego

package fmatrix

func reduce(c, t []float32, ids []code, m, n, groups int) { scalarReduce(c, t, ids, m, n, groups, 0) }
func patchReduce(c, t, b []float32, ids []code, offsets []uint32, m, n int) {
	scalarPatch(c, t, b, ids, offsets, n)
}
func fastMatch(x, y []float32, factor float32) bool { return false }

const simdCompare = false
