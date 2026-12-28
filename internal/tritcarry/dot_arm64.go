//go:build arm64 && !purego

package tritcarry

import "golang.org/x/sys/cpu"

//go:noescape
func dot128(dst *int32, z, b *int8, m int)

//go:noescape
func dotLong(dst *int32, z, b *int8, m, k int)

// The caller has already removed an incomplete group of ten rows.
func dotBlocks(dst []int32, z, b []int8, m, k int) bool {
	if !cpu.ARM64.HasASIMDDP {
		return false
	}
	if k == 128 {
		dot128(&dst[0], &z[0], &b[0], m)
	} else {
		dotLong(&dst[0], &z[0], &b[0], m, k)
	}
	return true
}
