//go:build (!armprobe || paintprobe) && (!arm64 || purego)

package indexpanel

func (p *PocketPlan) pocketNative(dst []int32, b []int8) int { return 0 }
