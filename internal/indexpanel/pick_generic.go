//go:build (!arm64 || purego) && (!armprobe || paintprobe)

package indexpanel

func (p *PickPlan) pickNative([]int32, []int8) int { return 0 }
