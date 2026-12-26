//go:build arm.6 && armprobe && code16probe && !purego

package indexpanel

import "unsafe"

//go:noescape
func codeExpandARM(out *uint32, b *int8)

//go:noescape
func codeTripleARM(out *uint32, b *int8, n, narrow int)

//go:noescape
func codeWideARM(out *int32, rows *byte, w *uint32, m, d int)

//go:noescape
func codePairARM(out *int32, rows *byte, w *uint32, m, kind int) int

//go:noescape
func codeFlagARM(out *int32, rows *byte, w *uint32, m int, extra *byte)

func codeAligned(w []uint32, b []int8) bool {
	return uintptr(unsafe.Pointer(&w[0]))&7 == 0 && uintptr(unsafe.Pointer(&b[0]))&3 == 0
}
func codeDirectNative(dst []int32, b []int8, w []uint32, rows []byte, mode CodeMode) bool {
	return mode == CodeWide && codeSlotsNative(dst, b, w, rows, 5)
}
func codeSlotsNative(dst []int32, b []int8, w []uint32, rows []byte, d int) bool {
	if !codeAligned(w, b) {
		return false
	}
	codeExpandARM(&w[0], &b[0])
	w[256], w[257] = 0, 0
	codeWideARM(&dst[0], &rows[0], &w[0], len(dst)/4, d)
	return true
}
func codeBuildNative(w []uint32, b []int8, mode CodeMode) bool {
	if !codeAligned(w, b) || mode == Code16Linear {
		return false
	}
	if mode == Code16Near {
		codeTripleARM(&w[0], &b[24], 40, 1)
		codeTripleARM(&w[480], &b[0], 1, 0)
		codeTripleARM(&w[500], &b[12], 1, 1)
		codeNearFinish(w, b)
	} else {
		codeTripleARM(&w[0], &b[24], 40, 0)
		codeTripleARM(&w[480], &b[0], 1, 0)
		codeTripleARM(&w[494], &b[12], 1, 0)
		codeFinish(w, b, false)
	}
	return true
}
func codeScanNative(dst []int32, w []uint32, rows []byte, mode CodeMode) int {
	m := len(dst) / 4
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 {
		return 0
	}
	var kind int
	switch mode {
	case Code16:
	case Code16Near:
		kind = 1
	case Code16Side:
		kind = 2
	case Code24:
		codeFlagARM(&dst[0], &rows[0], &w[0], m, &rows[2*m])
		return m
	default:
		return 0
	}
	for i := 0; i < m; {
		// Return to Go only for the auxiliary square. The compact
		// order can skip even that when its indices are far apart.
		rest := codePairARM(&dst[4*i], &rows[2*i], &w[0], m-i, kind)
		if rest == 0 {
			return m
		}
		i = m - rest
		codeScanGo(dst[:4*i+4], w, rows, mode, i)
		i++
	}
	return m
}
