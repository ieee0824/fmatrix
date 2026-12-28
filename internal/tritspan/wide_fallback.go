//go:build !arm64 || purego

package tritspan

func wideNative(dst []int32, left, w []int8, m, k, n int) bool { return false }
