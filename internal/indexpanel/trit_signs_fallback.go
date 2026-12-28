//go:build !armprobe || (signsprobe && tritprobe && code16probe && statesprobe && (purego || !arm.6))

package indexpanel

func (*TritSigns) nativeSigns([]int32, []int8, []uint32) bool { return false }
