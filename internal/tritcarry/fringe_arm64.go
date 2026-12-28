//go:build arm64 && !purego

package tritcarry

import "golang.org/x/sys/cpu"

//go:noescape
func packFringeNEON(z, a *int8, t, k int) bool

//go:noescape
func fringeDot(dst *int32, z, b *int8, t, k, n int)

// Internal entry points only. The caller has checked the original
// shape and supplies one contiguous block of 1..4 rows, k%128 == 0.
func packFringeBlock(z, a []int8, t, k int) bool {
	return packFringeNEON(&z[0], &a[0], t, k)
}

func nativeFringe(dst []int32, z, b []int8, t, k, n int) bool {
	if !cpu.ARM64.HasASIMDDP {
		return false
	}
	fringeDot(&dst[0], &z[0], &b[0], t, k, n)
	return true
}
