//go:build arm64 && !purego

package tritvector

import "golang.org/x/sys/cpu"

//go:noescape
func oneDot(dst *int32, data *byte, b *int8, m int)

//go:noescape
func oneNEON(dst *int32, data *byte, b *int8, m int)

func mul1(dst []int32, data []byte, b []int8, m int) {
	switch {
	case cpu.ARM64.HasASIMDDP:
		oneDot(&dst[0], &data[0], &b[0], m)
	case cpu.ARM64.HasASIMD:
		oneNEON(&dst[0], &data[0], &b[0], m)
	default:
		mul1Go(dst, data, b, m)
	}
}
