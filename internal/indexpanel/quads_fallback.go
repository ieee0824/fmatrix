//go:build !armprobe || (quadsprobe && (purego || !arm.6))

package indexpanel

func (*Quads) quadsNative([]int32, []int8, []uint32) bool { return false }
