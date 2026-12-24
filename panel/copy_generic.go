//go:build !arm || !arm.6 || purego

package panel

func gather(out, src []int8, stride, width int)   { portableGather(out, src, stride, width) }
func scatter(dst, src []int32, stride, width int) { portableScatter(dst, src, stride, width) }
