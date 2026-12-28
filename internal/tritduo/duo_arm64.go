//go:build arm64 && !purego

package tritduo

import "golang.org/x/sys/cpu"

//go:noescape
func packNEON(dst *byte, a *int8, m int) bool

//go:noescape
func dotOne(dst *int32, a *byte, b *int8, m int)

//go:noescape
func mmTwo(dst *int32, a *byte, b *int8, m int)

func packTiles(dst []byte, a []int8, m int) bool {
	if cpu.ARM64.HasASIMD {
		return packNEON(&dst[0], &a[0], m)
	}
	return packGo(dst, a, m)
}
func multiply(dst []int32, a []byte, b []int8, m, n int) {
	switch {
	case n == 1 && cpu.ARM64.HasASIMDDP:
		dotOne(&dst[0], &a[0], &b[0], m)
	case n == 2 && cpu.ARM64.HasI8MM:
		mmTwo(&dst[0], &a[0], &b[0], m)
	default:
		mulGo(dst, a, b, m, n)
	}
}
