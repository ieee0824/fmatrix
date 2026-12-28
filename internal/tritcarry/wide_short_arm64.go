//go:build !purego

package tritcarry

import "golang.org/x/sys/cpu"

//go:noescape
func short4(dst *int32, z, w *int8, blocks, k int)

//go:noescape
func short6(dst *int32, z, w *int8, blocks, k int)

//go:noescape
func short8(dst *int32, z, w *int8, blocks, k int)

// Only complete ten-row blocks arrive here. The public wrapper checks
// dimensions, transposes the right and handles the remaining 1..9 rows.
func wideShort(dst []int32, z, w []int8, m, k, n int) bool {
	if !cpu.ARM64.HasI8MM {
		return false
	}
	switch n {
	case 4:
		short4(&dst[0], &z[0], &w[0], m/10, k)
	case 6:
		short6(&dst[0], &z[0], &w[0], m/10, k)
	case 8:
		short8(&dst[0], &z[0], &w[0], m/10, k)
	default:
		return false
	}
	return true
}
