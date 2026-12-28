//go:build !purego

package tritvector

import "golang.org/x/sys/cpu"

//go:noescape
func wideMM(dst *int32, data *byte, b *int8, strips int)

func wideStart(dst []int32, data []byte, b []int8, m int) int {
	if !cpu.ARM64.HasI8MM || m < 12 {
		return 0
	}
	wideMM(&dst[0], &data[0], &b[0], m/12)
	return 12 * (m / 12)
}
