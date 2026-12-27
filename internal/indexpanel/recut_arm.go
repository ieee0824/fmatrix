//go:build arm.6 && armprobe && recutprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func recutRulesARM(w *uint32, program *byte, n int)

//go:noescape
func recutRowsARM(dst *int32, rows *byte, w *uint32, n, width int)

func recutNativeRules(w []uint32, program []byte) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 {
		return false
	}
	recutRulesARM(&w[0], &program[0], len(program)/3)
	return true
}
func recutNativeScan(dst []int32, w []uint32, rows []byte, width int, paged bool) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 {
		return false
	}
	if paged {
		width = -1
	}
	recutRowsARM(&dst[0], &rows[0], &w[0], len(dst)/4, width)
	return true
}
