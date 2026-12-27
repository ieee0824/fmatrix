//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && (purego || !arm.6))

package indexpanel

func (*BitCutPlan) nativeSuffixes([]int32, []int8, []uint32) bool { return false }
