//go:build arm.6 && !purego && (!armprobe || radixprobe)

package indexpanel

import "unsafe"

//go:noescape
func radixLinesARM(w *uint32, b *int8, data *byte, base uint64, n int) int

//go:noescape
func radixPatchARM(dst *int32, b *int8, data *byte, n int)

func radixNativeLines(w []uint32, b []int8, data []byte, base uint64) int {
	if uintptr(unsafe.Pointer(&b[0]))&3 != 0 {
		return 0
	}
	return radixLinesARM(&w[0], &b[0], &data[0], base, len(w)/2)
}
func radixNativePatch(dst []int32, b []int8, data []byte) bool {
	radixPatchARM(&dst[0], &b[0], &data[0], len(data)/3)
	return true
}
