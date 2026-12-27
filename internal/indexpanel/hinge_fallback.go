//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && hopprobe && rotorprobe && hingeprobe && (purego || !arm.6))

package indexpanel

func (*HingePlan) nativeHinge([]int32, []int8, []uint32) bool { return false }
