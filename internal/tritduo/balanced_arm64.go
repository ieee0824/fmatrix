//go:build arm64 && !purego

package tritduo

import "golang.org/x/sys/cpu"

//go:noescape
func signedPackNEON(dst *byte, a *int8, m int) bool

//go:noescape
func signedOne(dst *int32, a *byte, b *int8, m int)

//go:noescape
func signedTwo(dst *int32, a *byte, b *int8, m int)

func packSigned(dst []byte, a []int8, m int) bool {
	if cpu.ARM64.HasASIMD {
		return signedPackNEON(&dst[0], &a[0], m)
	}
	return packSignedGo(dst, a, m)
}
func multiplySigned(dst []int32, a []byte, b []int8, m, n int) {
	switch {
	case n == 1 && cpu.ARM64.HasASIMDDP:
		signedOne(&dst[0], &a[0], &b[0], m)
	case n == 2 && cpu.ARM64.HasI8MM:
		signedTwo(&dst[0], &a[0], &b[0], m)
	default:
		mulSignedGo(dst, a, b, m, n)
	}
}
