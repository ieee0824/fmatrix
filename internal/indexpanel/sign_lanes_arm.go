//go:build arm.6 && !purego && (!armprobe || (lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe))

package indexpanel

import "unsafe"

//go:noescape
func signLanesARM(dst *byte, a *int8, m, layout int) uint32

func nativeSignLanes(dst []byte, a []int8, m, layout int) (bool, bool) {
	if uintptr(unsafe.Pointer(&a[0]))&3 != 0 || uintptr(unsafe.Pointer(&dst[0]))&3 != 0 {
		return false, false
	}
	return true, signLanesARM(&dst[0], &a[0], m, layout) == 0
}
