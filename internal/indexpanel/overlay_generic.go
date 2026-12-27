//go:build (purego || (!arm64 && !(arm && arm.6))) && (!armprobe || overlayprobe)

package indexpanel

func (*OverlayPlan) nativeOverlay([]int32, []int8, []uint32) bool { return false }
