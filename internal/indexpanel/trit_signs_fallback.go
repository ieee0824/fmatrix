//go:build (purego || !arm.6) && (!armprobe || (signsprobe && tritprobe && code16probe && statesprobe))

package indexpanel

func (*TritSigns) nativeSigns([]int32, []int8, []uint32) bool { return false }

func (*TritSigns) nativePlanes([]int32, []int8, []uint32) bool { return false }
