//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && (purego || !arm.6))

package indexpanel

func (*TrioPlan) nativeTrios([]int32, []int8, []uint32) bool { return false }
