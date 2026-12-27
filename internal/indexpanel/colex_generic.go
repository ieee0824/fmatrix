//go:build (purego || (!arm64 && !(arm && arm.6))) && (!armprobe || colexprobe)

package indexpanel

func (*ColexPlan) nativeRuns([]int32, []int8, []uint32) bool  { return false }
func (*ColexPlan) nativeCross([]int32, []int8, []uint32) bool { return false }
