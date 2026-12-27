//go:build (purego || !arm64) && (!armprobe || cartesianprobe)

package indexpanel

func cartNativeSpread(dst, src []int32, d cartVec) bool      { return false }
func cartNativeCross(dst []int32, left, right []uint32) bool { return false }
