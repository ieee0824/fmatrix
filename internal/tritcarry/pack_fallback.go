//go:build !arm64 || purego

package tritcarry

func packBlocks(dst, a []int8, m, k int) (bool, bool) { return false, false }
