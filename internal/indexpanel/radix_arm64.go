//go:build !armprobe && !purego

package indexpanel

//go:noescape
func radixLinesARM64(w *uint32, b *int8, data *byte, base uint64, n int) int

//go:noescape
func radixPatchARM64(dst *int32, b *int8, data *byte, n int)

func radixNativeLines(w []uint32, b []int8, data []byte, base uint64) int {

	return radixLinesARM64(&w[0], &b[0], &data[0], base, len(w)/2)
}
func radixNativePatch(dst []int32, b []int8, data []byte) bool {
	radixPatchARM64(&dst[0], &b[0], &data[0], len(data)/3)
	return true
}
