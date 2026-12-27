//go:build !armprobe || (cutsprobe && pitchprobe && (purego || !arm.6))

package indexpanel

func pitchNative([]int32, []uint32, []byte, int) bool { return false }
