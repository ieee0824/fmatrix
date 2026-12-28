//go:build !arm64 || purego

package tritvector

func mul3(dst []int32, data []byte, b []int8, m int) { mul3Go(dst, data, b, m) }
