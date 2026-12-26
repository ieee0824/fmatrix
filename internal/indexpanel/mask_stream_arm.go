//go:build arm.6 && armprobe && maskstreamprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func maskStreamRows(dst *int32, masks *byte, table *uint32, rows, id int)

func maskStreamRun(dst []int32, masks []byte, w []uint32, m, width, id int) int {
	if uintptr(unsafe.Pointer(&masks[0]))&3 != 0 {
		return 0
	}
	if width == 32 {
		unionRows(&dst[0], (*uint32)(unsafe.Pointer(&masks[0])), &w[0], m, id)
		return m
	}
	count := m / 32 * 32
	if count > 0 {
		maskStreamRows(&dst[0], &masks[0], &w[0], count, id)
	}
	return count
}
