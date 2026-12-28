//go:build !armprobe || (maskprobe && tritprobe && code16probe && statesprobe && (purego || !arm.6))

package indexpanel

func (*TritMasks) nativeMasks([]int32, []int8, []uint32) bool { return false }
