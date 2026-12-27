//go:build !armprobe && !purego

package indexpanel

//go:noescape
func digitCrossARM64(dst *int32, left, right *uint32, m, n int)

//go:noescape
func digitPatchARM64(dst *int32, x uint64, n int)

func digitNativeCross(dst []int32, left, right []uint32, exact bool) bool {
	if exact {
		return cartNativeCross(dst, left, right)
	}
	digitCrossARM64(&dst[0], &left[0], &right[0], len(left)/2, len(right)/2)
	return true
}

func digitNativePatch(dst []int32, x uint64) bool {
	if len(dst) < 16 {
		return false
	}
	digitPatchARM64(&dst[0], x, len(dst)/4)
	return true
}
