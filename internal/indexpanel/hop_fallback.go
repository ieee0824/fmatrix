//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && hopprobe && (purego || !arm.6))

package indexpanel

func (*HopPlan) nativeHop([]int32, []int8, []uint32) bool { return false }
