//go:build arm.6 && armprobe && quotaprobe && !purego

package indexpanel

import "unsafe"

func quotaNative(b []int8, work []uint32) bool {
	// Aligned word loads from B, aligned doubleword loads from the table.
	return uintptr(unsafe.Pointer(&b[0]))&3 == 0 && (len(work) == 0 || uintptr(unsafe.Pointer(&work[0]))&7 == 0)
}
