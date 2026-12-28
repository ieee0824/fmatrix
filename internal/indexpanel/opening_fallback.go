//go:build !armprobe || (openingprobe && (purego || !arm.6))

package indexpanel

func (*Opening) nativeOpening([]int32, []int8, []uint32, int) (uint32, bool) { return 0, false }
