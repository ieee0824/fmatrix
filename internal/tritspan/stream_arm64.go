//go:build !purego

package tritspan

import "golang.org/x/sys/cpu"

//go:noescape
func spanStream1(dst *int32, left, b *int8, m, k, rows int)

//go:noescape
func spanStream2(dst *int32, left, b *int8, m, k, rows int)

func streamNative(dst []int32, left, b []int8, m, k, n, rows int) bool {
	if !cpu.ARM64.HasI8MM {
		return false
	}
	if n == 1 {
		spanStream1(&dst[0], &left[0], &b[0], m, k, rows)
	} else {
		spanStream2(&dst[0], &left[0], &b[0], m, k, rows)
	}
	return true
}
