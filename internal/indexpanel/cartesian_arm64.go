//go:build !armprobe && !purego

package indexpanel

//go:noescape
func cartSpreadARM64(dst, src, delta *int32, n int)

//go:noescape
func cartCrossARM64(dst *int32, left, right *uint32, m, n int)

func cartNativeSpread(dst, src []int32, d cartVec) bool {
	cartSpreadARM64(&dst[0], &src[0], &d[0], len(dst)/4)
	return true
}
func cartNativeCross(dst []int32, left, right []uint32) bool {
	cartCrossARM64(&dst[0], &left[0], &right[0], len(left)/2, len(right)/2)
	return true
}
