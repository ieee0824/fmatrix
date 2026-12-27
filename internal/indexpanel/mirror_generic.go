//go:build (purego || (!arm64 && !(arm && arm.6))) && (!armprobe || mirrorprobe)

package indexpanel

func (*MirrorPlan) nativeMirror([]int32, []int8, []uint32, *[4]int32) bool { return false }
