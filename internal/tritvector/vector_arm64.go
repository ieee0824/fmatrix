//go:build arm64 && !purego

package tritvector

import "golang.org/x/sys/cpu"

//go:noescape
func packNEON(dst *byte, a *int8, m int) bool

//go:noescape
func mulI8MM(dst *int32, data *byte, b *int8, m int)

//go:noescape
func mulDot(dst *int32, data *byte, b *int8, m int)

//go:noescape
func mulNEON(dst *int32, data *byte, b *int8, m int)

func pack(dst []byte, a []int8, m int) bool {
	if cpu.ARM64.HasASIMD {
		return packNEON(&dst[0], &a[0], m)
	}
	return packGo(dst, a, m)
}

func mul(dst []int32, data []byte, b []int8, m int) {
	switch {
	case cpu.ARM64.HasI8MM && (m > 1 || !cpu.ARM64.HasASIMDDP):
		mulI8MM(&dst[0], &data[0], &b[0], m)
	case cpu.ARM64.HasASIMDDP:
		mulDot(&dst[0], &data[0], &b[0], m)
	case cpu.ARM64.HasASIMD:
		mulNEON(&dst[0], &data[0], &b[0], m)
	default:
		mulGo(dst, data, b, m)
	}
}
