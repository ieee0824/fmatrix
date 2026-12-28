//go:build !armprobe || (alternatingprobe && (purego || !arm.6))

package indexpanel

func (*Alternating) nativeAlternating([]int32, []int8, []uint32, int, int) bool { return false }
