//go:build (!armprobe && (purego || !arm64)) || (armprobe && pivotprobe)

package indexpanel

func nativeDigits([]int32, *Union, []uint32, PivotMode, uint32) bool { return false }
