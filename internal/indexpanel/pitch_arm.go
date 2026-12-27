//go:build !purego && arm.6 && armprobe && cutsprobe && pitchprobe

package indexpanel

import "unsafe"

//go:noescape
func pitchRowsARM(dst *int32, rows *byte, w *uint32, m, pitchB int)

func pitchNative(dst []int32, w []uint32, rows []byte, pitchB int) bool {
	// ARMv6 LDRD expects aligned pairs. Every supported pitch preserves
	// the alignment of the first table.
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 {
		return false
	}
	pitchRowsARM(&dst[0], &rows[0], &w[0], len(dst)/4, pitchB)
	return true
}
