//go:build !arm64 || purego

package tritcarry

func dotBlocks(dst []int32, z, b []int8, m, k int) bool { return false }
