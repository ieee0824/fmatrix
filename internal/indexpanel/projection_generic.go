//go:build !armprobe && (purego || !arm64)

package indexpanel

func projectNative([]int32, []uint32, []uint32, int, *[5]int, *[5]int) bool { return false }
