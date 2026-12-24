//go:build arm.6 && !purego

package colpair

import "unsafe"

//go:noescape
func indexWords(dst *int, src *int8, end, base int) int

func positions(dst []int, src []int8, base int) []int {
	if len(src) < 4 || len(dst) < len(src) || uintptr(unsafe.Pointer(&src[0]))&3 != 0 {
		return scalarPositions(dst, src, base)
	}
	end := len(src) &^ 3
	n := indexWords(&dst[0], &src[0], base+end, base)
	for j := end; j < len(src); j++ {
		if src[j] != 0 {
			dst[n] = base + j
			n++
		}
	}
	return dst[:n]
}
