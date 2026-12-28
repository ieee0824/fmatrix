//go:build !arm64 || purego

package tritcarry

func wideSix(dst []int32, z, w []int8, m, k, n int) bool { return false }
