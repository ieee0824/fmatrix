//go:build !armprobe || (paintprobe && zerofastprobe && (purego || !arm.6))

package indexpanel

func (p *PaintPlan) nativePaintZero([]int32, []int8, []uint32) bool { return false }
