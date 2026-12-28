//go:build arm64 && !purego

package tritcarry

import "golang.org/x/sys/cpu"

//go:noescape
func linear28One(dst *int32, z, b *int8, m, k, rows int)

//go:noescape
func linear28Two(dst *int32, z, b *int8, m, k, rows int)

// The caller supplies a validated positive multiple of ten rows and
// exact slices, including only the full groups in this call.
func linear28Stream(dst []int32, z, b []int8, m, k, n int) bool {
	switch {
	case n == 1 && cpu.ARM64.HasASIMDDP:
		linear28One(&dst[0], &z[0], &b[0], m, k, 40)
	case n == 2 && cpu.ARM64.HasI8MM:
		linear28Two(&dst[0], &z[0], &b[0], m, k, 40)
	default:
		return false
	}
	return true
}
