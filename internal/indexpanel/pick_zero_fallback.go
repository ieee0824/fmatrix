//go:build !armprobe || (paintprobe && zerofastprobe && (!arm || !arm.6 || purego))

package indexpanel

func (*PickPlan) pickZeroRows([]int32, []int8) int { return 0 }
