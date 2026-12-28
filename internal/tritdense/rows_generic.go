//go:build !arm64 || purego

package tritdense

func rowsNative(dst []int32, a, b []int8, m, k, n int) bool { return false }
