//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && votesprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func voteFixARM(dst *int32, b *int8, events *uint32, add, sub int)

func voteNative(dst []int32, b []int8, fix []uint32) bool {
	if uintptr(unsafe.Pointer(&b[0]))&3 != 0 {
		return false
	}
	n := int(fix[0])
	voteFixARM(&dst[0], &b[0], &fix[1], n, len(fix)-1-n)
	return true
}
