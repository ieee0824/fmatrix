//go:build !arm64 || purego

package tritvector

func mul2(dst []int32, data []byte, b []int8, m int) {
	mul2Go(dst, data, b, m)
}
