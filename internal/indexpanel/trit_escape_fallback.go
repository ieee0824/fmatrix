//go:build !armprobe || (escapeprobe && tritprobe && code16probe && statesprobe && (purego || !arm.6))

package indexpanel

func (*TritEscape) nativeEscape([]int32, []int8, []uint32) bool { return false }
