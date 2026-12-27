//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && (purego || !arm.6))

package indexpanel

func gridTransformNative([]uint32, int) bool        { return false }
func gridScanNative([]int32, []byte, []uint32) bool { return false }
