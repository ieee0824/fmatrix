//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func mendSubtractARM(w *uint32, b *int8, z *byte, count int)

func mendSubtractNative(w []uint32, b []int8, z []byte, count int) bool {
	if uintptr(unsafe.Pointer(&b[0]))&3 != 0 {
		return false
	}
	mendSubtractARM(&w[0], &b[0], &z[0], count)
	return true
}
