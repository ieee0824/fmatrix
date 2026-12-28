//go:build !purego

package tritdense

import "golang.org/x/sys/cpu"

//go:noescape
func rowsDot(dst *int32, a, b *int8, m, k int)

//go:noescape
func rowsPair(dst *int32, a, b *int8, m, k int)

func rowsNative(dst []int32, a, b []int8, m, k, n int) bool {
	if !cpu.ARM64.HasASIMDDP {
		return false
	}
	if n == 1 {
		rowsDot(&dst[0], &a[0], &b[0], m, k)
	} else {
		rowsPair(&dst[0], &a[0], &b[0], m, k)
	}
	return true
}
