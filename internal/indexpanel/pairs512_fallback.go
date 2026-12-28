//go:build !armprobe || (pairs512probe && (purego || !arm.6))

package indexpanel

func (*Pairs512) pairsNative([]int32, []int8, []uint32) bool { return false }
