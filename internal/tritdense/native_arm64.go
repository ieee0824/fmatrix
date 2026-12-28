//go:build !purego

package tritdense

import "golang.org/x/sys/cpu"

//go:noescape
func rightNEON(dst, src *int8, blocks, stride, cols int)

//go:noescape
func dotNative(dst *int32, a, b *int8, strips, blocks, step, pitch int)

//go:noescape
func mmNative(dst *int32, a, b *int8, strips, blocks, step, cols int)

func transpose(dst, src []int8, k, stride, cols int) int {
	if !cpu.ARM64.HasASIMD || k < 8 || cols < 2 || cols != stride && cols != 8 {
		return 0
	}
	rightNEON(&dst[0], &src[0], k/8, stride, cols)
	return k &^ 7
}

func multiply(dst []int32, a, b []int8, strips, blocks, stride, cols int) {
	if cols >= 2 && cpu.ARM64.HasI8MM {
		mmNative(&dst[0], &a[0], &b[0], strips, blocks, 4*stride, cols)
		return
	}
	if cpu.ARM64.HasASIMDDP {
		for j := range cols {
			dotNative(&dst[j], &a[0], &b[8*j], strips, blocks, 4*stride, 8*width(cols))
		}
		return
	}
	multiplyGo(dst, a, b, strips, blocks, stride, cols)
}
