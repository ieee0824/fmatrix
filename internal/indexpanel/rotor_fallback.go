//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && hopprobe && rotorprobe && (purego || !arm.6))

package indexpanel

func (*RotorPlan) nativeRotor([]int32, []int8, []uint32) bool { return false }
