//go:build !arm64 || purego

package tritcarry

func packFiveBlocks(dst, a []int8, m, k int) (bool, bool) { return false, false }

func packShortBlocks(dst, a []int8, m, k int) (bool, bool) { return false, false }

func pack28Blocks(dst, a []int8, m, k int) (bool, bool) { return false, false }
