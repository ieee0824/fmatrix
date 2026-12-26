//go:build !armprobe && (purego || !arm64)

package indexpanel

func subsetFillNative([]uint32, []uint32, []uint32, []uint16) bool     { return false }
func subsetRowsNative([]int32, []byte, []uint32, [3]int, int, int) int { return 0 }
