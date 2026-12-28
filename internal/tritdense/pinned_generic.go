//go:build !arm64 || purego

package tritdense

func pinned(dst []int32, a, b []int8, m int) bool { return false }
