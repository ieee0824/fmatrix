//go:build arm.6 && !purego

package tritfew

import "unsafe"

//go:noescape
func guardCountARM(a *int8, table, dst *uint16, n int)

func guardCount(dst []uint16, a []int8) {
	if uintptr(unsafe.Pointer(&a[0]))&3 == 0 {
		guardCountARM(&a[0], &guardCounts[0], &dst[0], len(dst))
		return
	}
	guardCountGo(dst, a)
}
