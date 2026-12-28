//go:build !purego

package tritcarry

//go:noescape
func packNEON(dst, a *int8, groups, k int) bool

// Pack supplies disjoint buffers, a positive multiple of ten rows and
// a positive multiple of 128 columns. An invalid result discards dst.
func packBlocks(dst, a []int8, m, k int) (bool, bool) {
	return true, packNEON(&dst[0], &a[0], m/10, k)
}
