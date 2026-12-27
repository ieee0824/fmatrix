//go:build arm.6 && armprobe && partialprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func partialARM(dst *int32, rows *byte, w *uint32, n int, total uint64, mode int)

//go:noescape
func projectionBlock(dst *uint32, seed uint64, delta *uint64, width int)

func partialBlock(w []uint32, seed uint64, delta *uint64, width int) bool {
	projectionBlock(&w[0], seed, delta, width)
	return true
}

func partialNative(dst []int32, rows []byte, w []uint32, total uint64, mode PartialMode) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&rows[0]))&3 != 0 {
		return false
	}
	partialARM(&dst[0], &rows[0], &w[0], len(dst)/4, total, int(mode))
	return true
}
