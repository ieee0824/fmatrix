//go:build (purego || !arm.6) && (!armprobe || digit3probe && tritprobe && code16probe && statesprobe)

package indexpanel

func (*TritDigits) nativeDigits([]int32, []int8, []uint32) bool { return false }
