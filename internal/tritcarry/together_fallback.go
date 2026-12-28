//go:build !arm64 || purego

package tritcarry

func nativeTogether([]int32, []int8, []int8, int, int, int) bool { return false }
