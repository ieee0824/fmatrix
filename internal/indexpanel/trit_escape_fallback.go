//go:build (purego || !arm.6) && (!armprobe || escapeprobe && tritprobe && code16probe && statesprobe)

package indexpanel

func (*TritEscape) nativeEscape([]int32, []int8, []uint32) bool { return false }
