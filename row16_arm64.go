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

// There are 32 possible signed powers of two, shared by every group.
var patch8Scales = func() [32]float32 {
	var table [32]float32
	for i := range table {
		_, table[i] = localCode(byte(i * 8))
	}
	return table
}()

//go:noescape
func row8Tile(c, table *float32, refs *byte, blocks, stride, groups int, scales *float32)

func reduceByteRows(c, table []float32, refs []byte, m, n, width, groups int) int {
	if width != 8 || m < 4 {
		return 0
	}
	row8Tile(&c[0], &table[0], &refs[0], m/4, n*4, groups, &patch8Scales[0])
	return m &^ 3
}
