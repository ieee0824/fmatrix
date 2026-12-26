//go:build arm.6 && armprobe && localpatchprobe && !purego

package indexpanel

//go:noescape
func localOneAsm(dst *int32, src *byte, b *int8, n int)

//go:noescape
func localManyAsm(dst *int32, src *byte, w *uint32, n int)

func localScanNative(dst []int32, w []uint32, rows, bias []byte) bool {
	if len(bias) > 0 {
		codeFlagARM(&dst[0], &rows[0], &w[0], len(dst)/4, &bias[0])
	} else {
		codePairARM(&dst[0], &rows[0], &w[0], len(dst)/4, 2)
	}
	return true
}

func localAddNative(dst []int32, b []int8, w []uint32, one, many []byte) bool {
	if len(one) > 0 {
		localOneAsm(&dst[0], &one[0], &b[0], len(one)/2)
	}
	if len(many) > 0 {
		localManyAsm(&dst[0], &many[0], &w[0], len(many)/4)
	}
	return true
}
