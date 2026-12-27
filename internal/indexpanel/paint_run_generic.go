//go:build (!armprobe || paintprobe) && (purego || !arm64)

package indexpanel

func (p *PaintPlan) nativePaint([]int32, []int8, []uint32) bool { return false }
