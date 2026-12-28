//go:build !arm64 || purego

package tritdense

func transpose(dst, src []int8, k, stride, cols int) int { return 0 }

func multiply(dst []int32, a, b []int8, strips, blocks, stride, cols int) {
	multiplyGo(dst, a, b, strips, blocks, stride, cols)
}
