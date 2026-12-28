//go:build (purego || !arm.6) && (!armprobe || tritprobe && code16probe && statesprobe)

package indexpanel

func (*Trit) tritNative([]int32, []int8, []uint32) bool { return false }
