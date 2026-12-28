//go:build !purego

package tritvector

import "golang.org/x/sys/cpu"

//go:noescape
func threeMM(dst *int32, data *byte, b *int8, m int)

//go:noescape
func threeDot(dst *int32, data *byte, b *int8, m int)

//go:noescape
func threeNEON(dst *int32, data *byte, b *int8, m int)

func mul3(dst []int32, data []byte, b []int8, m int) {
	switch {
	case cpu.ARM64.HasI8MM && (m > 1 || !cpu.ARM64.HasASIMDDP):
		threeMM(&dst[0], &data[0], &b[0], m)
	case cpu.ARM64.HasASIMDDP:
		threeDot(&dst[0], &data[0], &b[0], m)
	case cpu.ARM64.HasASIMD:
		threeNEON(&dst[0], &data[0], &b[0], m)
	default:
		mul3Go(dst, data, b, m)
	}
}
