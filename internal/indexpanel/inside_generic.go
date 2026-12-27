//go:build (purego || (!arm64 && (!arm || !arm.6))) && !armprobe

package indexpanel

func insideNativeCross([]int32, []uint32, []uint32) bool     { return false }
func insideNativeLines([]uint32, []int8, []byte, uint64) int { return 0 }
func insideNativePatch([]int32, []int8, []byte) bool         { return false }
