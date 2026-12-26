//go:build !armprobe && (purego || !arm64)

package indexpanel

func uniqueNative([]int32, []uint32, []uint32, *UniqueHoles) bool { return false }
