//go:build arm64 && !purego

package tritvector

import "golang.org/x/sys/cpu"

//go:noescape
func twoMM(dst *int32, data *byte, b *int8, m int)

//go:noescape
func twoDot(dst *int32, data *byte, b *int8, m int)

//go:noescape
func twoNEON(dst *int32, data *byte, b *int8, m int)

func mul2(dst []int32, data []byte, b []int8, m int) {
	switch {
	case cpu.ARM64.HasI8MM && (m > 1 || !cpu.ARM64.HasASIMDDP):
		twoMM(&dst[0], &data[0], &b[0], m)
	case cpu.ARM64.HasASIMDDP:
		twoDot(&dst[0], &data[0], &b[0], m)
	case cpu.ARM64.HasASIMD:
		twoNEON(&dst[0], &data[0], &b[0], m)
	default:
		mul2Go(dst, data, b, m)
	}
}
