//go:build !armprobe || (digit3probe && tritprobe && code16probe && statesprobe && (purego || !arm.6))

package indexpanel

func (*TritDigits) nativeDigits([]int32, []int8, []uint32) bool { return false }
