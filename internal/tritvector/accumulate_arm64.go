//go:build arm64 && !purego

package tritvector

import "golang.org/x/sys/cpu"

//go:noescape
func addTwoMM(dst *int32, data *byte, b *int8, m int)

func add2Native(dst []int32, data []byte, b []int8, m int) bool {
	if !cpu.ARM64.HasI8MM {
		return false
	}
	addTwoMM(&dst[0], &data[0], &b[0], m)
	return true
}
