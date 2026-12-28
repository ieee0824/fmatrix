//go:build !arm64 || purego

package tritcarry

func packFringeBlock(z, a []int8, t, k int) bool               { return packFringeGo(z, a, t, k) }
func nativeFringe([]int32, []int8, []int8, int, int, int) bool { return false }
