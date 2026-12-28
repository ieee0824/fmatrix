//go:build !purego

package tritdense

import "golang.org/x/sys/cpu"

//go:noescape
func dot128(dst *int32, a, b *int8, m int)

func pinned(dst []int32, a, b []int8, m int) bool {
	if !cpu.ARM64.HasASIMDDP {
		return false
	}
	dot128(&dst[0], &a[0], &b[0], m)
	return true
}
