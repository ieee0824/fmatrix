//go:build arm.6 && armprobe && cutsprobe && !purego

package indexpanel

import "unsafe"

func cutLUTNative([]int32, []uint32, []byte, int) bool { return false }

//go:noescape
func cutRowsARM(dst *int32, rows *byte, w *uint32, n, width int)

func cutNativeBuild([]uint32, []int8, []byte, []byte) bool { return false }
func cutNativeScan(dst []int32, w []uint32, rows []byte, width int) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 {
		return false
	}
	cutRowsARM(&dst[0], &rows[0], &w[0], len(dst)/4, width)
	return true
}
func cutNativeTriple(dst []int32, w []uint32, rows []byte, tagged bool) bool {
	if tagged {
		return false
	}
	return cutNativeScan(dst, w, rows, 0)
}
