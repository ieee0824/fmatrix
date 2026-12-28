//go:build (purego || !arm.6) && (!armprobe || maskprobe && tritprobe && code16probe && statesprobe)

package indexpanel

func (*TritSkip) nativeSkip([]int32, []int8, []uint32) bool { return false }
