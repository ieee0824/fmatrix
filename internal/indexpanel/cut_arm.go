//go:build arm.6 && armprobe && cutsprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func cutLUTARM(dst *int32, rows *byte, w *uint32, n, width int)

//go:noescape
func cutTaggedARM(dst *int32, rows *byte, w *uint32, n int)

func cutLUTNative(dst []int32, w []uint32, rows []byte, width int) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 {
		return false
	}
	cutLUTARM(&dst[0], &rows[0], &w[0], len(dst)/4, width)
	return true
}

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
	if !tagged {
		return cutNativeScan(dst, w, rows, 0)
	}
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 {
		return false
	}
	cutTaggedARM(&dst[0], &rows[0], &w[0], len(dst)/4)
	return true
}
