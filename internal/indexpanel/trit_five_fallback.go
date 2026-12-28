//go:build !armprobe || (fiveprobe && tritprobe && code16probe && statesprobe && (purego || !arm.6))

package indexpanel

func (*TritFive) nativeFive([]int32, []int8, []uint32) bool { return false }
