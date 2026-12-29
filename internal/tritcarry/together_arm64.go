//go:build arm64 && !purego

package tritcarry

import "golang.org/x/sys/cpu"

//go:noescape
func togetherDot(dst *int32, z, b *int8, r, k, n int)

// The caller has checked the plan and the scan size. A full group
// has four rows and takes exactly k bytes of left storage.
func nativeTogether(dst []int32, z, b []int8, r, k, n int) bool {
	if !cpu.ARM64.HasASIMDDP {
		return false
	}
	togetherDot(&dst[0], &z[0], &b[0], r, k, n)
	return true
}
