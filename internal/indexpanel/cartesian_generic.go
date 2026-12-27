//go:build (purego || (!arm64 && (!arm || !arm.6 || (armprobe && !cartesianfastprobe)))) && (!armprobe || cartesianprobe)

package indexpanel

func cartNativeSpread(dst, src []int32, d cartVec) bool      { return false }
func cartNativeCross(dst []int32, left, right []uint32) bool { return false }
