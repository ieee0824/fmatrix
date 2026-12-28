//go:build !arm64 || purego

package tritvector

func wideStart(dst []int32, data []byte, b []int8, m int) int { return 0 }
