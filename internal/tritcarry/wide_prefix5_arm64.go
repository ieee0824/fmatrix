//go:build !purego

package tritcarry

//go:noescape
func packPrefix5NEON(dst, a *int8, groups, k int) bool

// The caller provides complete ten-row groups and k divisible by 128.
// Every input byte is checked, including the final group.
func packFiveBlocks(dst, a []int8, m, k int) (bool, bool) {
	return true, packPrefix5NEON(&dst[0], &a[0], m/10, k)
}

//go:noescape
func packShortNEON(dst, a *int8, groups, k int) bool

// Same layout and validation, with the fifth coefficient changed to 84.
func packShortBlocks(dst, a []int8, m, k int) (bool, bool) {
	return true, packShortNEON(&dst[0], &a[0], m/10, k)
}

//go:noescape
func pack28NEON(dst, a *int8, groups, k int) bool

func pack28Blocks(dst, a []int8, m, k int) (bool, bool) {
	return true, pack28NEON(&dst[0], &a[0], m/10, k)
}
