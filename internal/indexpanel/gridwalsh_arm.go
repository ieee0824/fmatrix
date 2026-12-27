//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func gridWalshARM(data *uint32, n int)

func gridTransformNative(w []uint32, n int) bool {
	gridWalshARM(&w[0], n)
	return true
}

func gridScanNative(dst []int32, ids []byte, w []uint32) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 {
		return false
	}
	trioShortARM(&dst[0], &ids[0], &w[0], len(ids)/2, 2048, 2)
	return true
}
