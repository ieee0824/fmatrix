//go:build !purego

package tritcarry

import "golang.org/x/sys/cpu"

//go:noescape
func carry2(dst *int32, z, b, w *int8, blocks, k int)

//go:noescape
func carry4(dst *int32, z, b, w *int8, blocks, k int)

// The caller owns validation and handles the last 1..9 rows separately.
// Each block is exactly 10 rows, and each call transposes a fresh right.
func mmBlocks(dst []int32, z, b, w []int8, m, k, n int) bool {
	if !cpu.ARM64.HasI8MM {
		return false
	}
	switch n {
	case 2:
		carry2(&dst[0], &z[0], &b[0], &w[0], m/10, k)
	case 4:
		carry4(&dst[0], &z[0], &b[0], &w[0], m/10, k)
	default:
		return false
	}
	return true
}
