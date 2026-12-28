//go:build arm.6 && armprobe && octetprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func octetARM(dst, src *byte, blocks int, rotate bool) uint32

func octetPrefix(dst, in []byte, rotate bool) (int, uint32) {
	n := len(dst) &^ 3
	if n == 0 || (uintptr(unsafe.Pointer(&in[0]))|uintptr(unsafe.Pointer(&dst[0])))&3 != 0 {
		return 0, 0
	}
	return n, octetARM(&dst[0], &in[0], n/4, rotate)
}
