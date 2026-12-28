//go:build !armprobe || (walkprobe && tritprobe && code16probe && statesprobe && (purego || !arm.6))

package indexpanel

func (*TritWalk) nativeWalk([]int32, []int8, []uint32) bool { return false }
