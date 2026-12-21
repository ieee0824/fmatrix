//go:build !purego

package fmatrix

import "unsafe"

// Go arm64 is little-endian. PackRow16 creates a private, word-aligned
// slice, each coefficient section starts at a 4-byte boundary and the
// copy is exactly one already validated row fragment. No external pointers.
func copyCoefficients(dst []float32, src []byte) {
	src = src[:4*len(dst)]
	copy(dst, unsafe.Slice((*float32)(unsafe.Pointer(&src[0])), len(dst)))
}

//go:noescape
func row16Tile(c, table *float32, refs *byte, blocks, stride, groups int)

func reduceRows(c, table []float32, refs []byte, m, n, width, groups int) int {
	if width != 8 || m < 4 {
		return 0
	}
	row16Tile(&c[0], &table[0], &refs[0], m/4, n*4, groups)
	return m &^ 3
}
