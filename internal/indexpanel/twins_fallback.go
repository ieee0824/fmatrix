//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && (purego || !arm.6))

package indexpanel

func (*TwinPlan) nativeTwins([]int32, []int8, []uint32) bool { return false }
