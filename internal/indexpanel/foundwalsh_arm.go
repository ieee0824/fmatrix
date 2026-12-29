//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func foundScatterARM(w *uint32, b *int8, z *byte, count int)

func foundScatterNative(w []uint32, b []int8, z []byte, count int) bool {
	if uintptr(unsafe.Pointer(&b[0]))&3 != 0 {
		return false
	}
	foundScatterARM(&w[0], &b[0], &z[0], count)
	return true
}
