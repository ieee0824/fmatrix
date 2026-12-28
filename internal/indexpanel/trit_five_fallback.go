//go:build (purego || !arm.6) && (!armprobe || fiveprobe && tritprobe && code16probe && statesprobe)

package indexpanel

func (*TritFive) nativeFive([]int32, []int8, []uint32) bool { return false }
