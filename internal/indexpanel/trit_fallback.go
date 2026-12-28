//go:build !armprobe || (tritprobe && code16probe && statesprobe && (purego || !arm.6))

package indexpanel

func (*Trit) tritNative([]int32, []int8, []uint32) bool { return false }
