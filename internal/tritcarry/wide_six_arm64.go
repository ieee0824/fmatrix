//go:build arm64 && !purego

package tritcarry

import "golang.org/x/sys/cpu"

//go:noescape
func six4(dst *int32, z, w *int8, m, k int)

//go:noescape
func six6(dst *int32, z, w *int8, m, k int)

//go:noescape
func six8(dst *int32, z, w *int8, m, k int)

// Inputs are ten-row blocks and the common, already packed right panel.
func wideSix(dst []int32, z, w []int8, m, k, n int) bool {
	if !cpu.ARM64.HasI8MM {
		return false
	}
	switch n {
	case 4:
		six4(&dst[0], &z[0], &w[0], m, k)
	case 6:
		six6(&dst[0], &z[0], &w[0], m, k)
	case 8:
		six8(&dst[0], &z[0], &w[0], m, k)
	default:
		return false
	}
	return true
}
