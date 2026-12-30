//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && (purego || !arm.6))

package indexpanel

func mendSubtractNative([]uint32, []int8, []byte, int) bool { return false }
