//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && (purego || !arm.6))

package indexpanel

func stripEightNative([]int32, []uint32, []byte, int) bool { return false }
