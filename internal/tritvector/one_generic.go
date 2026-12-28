//go:build !arm64 || purego

package tritvector

func mul1(dst []int32, data []byte, b []int8, m int) {
	mul1Go(dst, data, b, m)
}
