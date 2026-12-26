//go:build arm.6 && armprobe && (holesprobe || quickprobe) && !purego

package indexpanel

//go:noescape
func shortRows(dst *int32, src *byte, w *uint32, rows, id int)

func degreeBlocks(b []int8, w []uint32, q, stride int) bool {
	// A32 pivotBlock emits (0,2),(1,3). Only enable it for matched scans.
	return stride == 3 && q >= 19 && q <= 21 && quotaNative(b, w)
}

func pairedNative(dst []int32, src []byte, w []uint32, m, q, g, stride int) int {
	if stride != 24 || q < 19 || q > 21 || g < 2 || g > 4 {
		return 0
	}
	shortRows(&dst[0], &src[0], &w[0], m, (q-19)*3+g-2)
	return m
}
