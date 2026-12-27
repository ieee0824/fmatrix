//go:build arm.6 && !purego && (!armprobe || insideprobe)

package indexpanel

//go:noescape
func insideCrossARM(dst *int32, left, right *uint32, m, n int)

func insideNativeCross(dst []int32, left, right []uint32) bool {
	if len(right) < 6 {
		return false
	}
	insideCrossARM(&dst[0], &left[0], &right[0], len(left)/2, len(right)/2)
	return true
}

func insideNativeLines([]uint32, []int8, []byte, uint64) int { return 0 }
func insideNativePatch([]int32, []int8, []byte) bool         { return false }
