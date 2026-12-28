//go:build arm.6 && !purego && (!armprobe || bookprobe && tritprobe && code16probe && statesprobe)

package indexpanel

import "unsafe"

func tritDirectDual(dst []byte, a []int8, m int) bool {
	if uintptr(unsafe.Pointer(&a[0]))&3 != 0 || uintptr(unsafe.Pointer(&dst[0]))&1 != 0 {
		return tritDirectDualGo(dst, a, m)
	}
	return tritDirectDualARM(&dst[0], &a[0], len(dst), m) != 0
}

//go:noescape
func tritDirectDualARM(dst *byte, a *int8, size, m int) (ok uint32)
