//go:build !arm64 || purego

package tritspan

func streamNative(dst []int32, left, b []int8, m, k, n, rows int) bool { return false }
