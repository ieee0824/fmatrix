//go:build arm.6 && !purego && (!armprobe || cartesianfastprobe)

package indexpanel

//go:noescape
func cartSpreadARM(dst, src, delta *int32, n int)

//go:noescape
func cartCrossARM(dst *int32, left, right *uint32, m, n int)

func cartNativeSpread(dst, src []int32, d cartVec) bool {
	cartSpreadARM(&dst[0], &src[0], &d[0], len(dst)/4)
	return true
}

func cartNativeCross(dst []int32, left, right []uint32) bool {
	cartCrossARM(&dst[0], &left[0], &right[0], len(left)/2, len(right)/2)
	return true
}
