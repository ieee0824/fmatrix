//go:build arm64 && !purego

package tritlane

import "golang.org/x/sys/cpu"

//go:noescape
func packNEON(dst *byte, a *int8, m int) bool

//go:noescape
func dotLane(dst *int32, a *byte, b *int8, m int)

//go:noescape
func dotDup(dst *int32, a *byte, b *int8, m int)

func multiplyDup(dst []int32, a []byte, b []int8, m int) {
	if cpu.ARM64.HasASIMDDP {
		dotDup(&dst[0], &a[0], &b[0], m)
		return
	}
	mulGo(dst, a, b, m)
}

func packRows(dst []byte, a []int8, m int) bool {
	if cpu.ARM64.HasASIMD {
		return packNEON(&dst[0], &a[0], m)
	}
	return packGo(dst, a, m)
}
func multiply(dst []int32, a []byte, b []int8, m int) {
	if cpu.ARM64.HasASIMDDP {
		dotLane(&dst[0], &a[0], &b[0], m)
		return
	}
	mulGo(dst, a, b, m)
}
