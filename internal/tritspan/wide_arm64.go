//go:build !purego

package tritspan

import "golang.org/x/sys/cpu"

//go:noescape
func spanWide6(dst *int32, left, right *int8, m, k int)

//go:noescape
func spanWide8(dst *int32, left, right *int8, m, k int)

func wideNative(dst []int32, left, w []int8, m, k, n int) bool {
	if !cpu.ARM64.HasI8MM {
		return false
	}
	if n == 6 {
		spanWide6(&dst[0], &left[0], &w[0], m, k)
	} else {
		spanWide8(&dst[0], &left[0], &w[0], m, k)
	}
	return true
}
