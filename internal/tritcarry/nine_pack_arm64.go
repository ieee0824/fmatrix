//go:build arm64 && !purego

package tritcarry

//go:noescape
func packNineNEON(dst, a *int8, groups, k int) bool

// The calling packer validates the positive full groups and inner length.
func packNine(dst, a []int8, m, k int) bool {
	return packNineNEON(&dst[0], &a[0], m/18, k)
}
