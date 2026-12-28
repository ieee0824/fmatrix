//go:build !armprobe || (ribbonprobe && (purego || !arm.6))

package indexpanel

func (*Ribbon) ribbonNative([]int32, []int8, []uint32) bool { return false }
