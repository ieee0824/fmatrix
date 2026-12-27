//go:build !purego && arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe

package indexpanel

import "unsafe"

//go:noescape
func stripEightARM(dst *int32, rows *byte, w *uint32, m, pitchB int)

func stripEightNative(dst []int32, w []uint32, rows []byte, pitchB int) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 {
		return false
	}
	stripEightARM(&dst[0], &rows[0], &w[0], len(dst)/4, pitchB)
	return true
}
