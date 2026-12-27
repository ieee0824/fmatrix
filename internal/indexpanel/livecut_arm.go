//go:build arm.6 && armprobe && livecutprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func liveBuildARM(w *uint32, b *int8, code *byte)

//go:noescape
func liveRowsARM(dst *int32, rows *byte, w *uint32, n, width int)

func liveNativeBuild(w []uint32, b []int8, code []byte) bool {
	if uintptr(unsafe.Pointer(&b[0]))&3 != 0 || uintptr(unsafe.Pointer(&w[0]))&7 != 0 {
		return false
	}
	liveBuildARM(&w[0], &b[0], &code[0])
	return true
}
func liveNativeScan(dst []int32, w []uint32, rows []byte, width int) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 {
		return false
	}
	liveRowsARM(&dst[0], &rows[0], &w[0], len(dst)/4, width)
	return true
}
