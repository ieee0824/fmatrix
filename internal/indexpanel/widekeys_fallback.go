//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && (purego || !arm.6))

package indexpanel

func (*WidePlan) nativeWide([]int32, []int8, []uint32) bool { return false }
