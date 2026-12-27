//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && votesprobe && (purego || !arm.6))

package indexpanel

func voteNative([]int32, []int8, []uint32) bool { return false }
