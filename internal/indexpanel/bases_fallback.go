//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && hopprobe && rotorprobe && hingeprobe && basesprobe && (purego || !arm.6))

package indexpanel

func (*BasesPlan) nativeBases([]int32, []int8, []uint32) bool { return false }
