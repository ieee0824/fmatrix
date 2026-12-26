//go:build arm.6 && armprobe && !purego

package indexpanel

import "unsafe"

// No NEON on ARM1176. Keep two pairs of 16-bit sums per output row.
//
//go:noescape
func pairRows(dst *int32, table *int8, codes *byte, desc *panel, blocks, count, wide int)

//go:noescape
func indexRows(dst *int32, b *int8, cols *byte, rows, degree int)

func mulBlocks(dst []int32, table []int8, codes []byte, desc []panel, blocks int, wide bool) int {
	w := 0
	if wide {
		w = 1
	}
	pairRows(&dst[0], &table[0], &codes[0], &desc[0], blocks, len(desc), w)
	return blocks * 32
}

func directRows(dst []int32, b []int8, columns []byte, m, d int) bool {
	if uintptr(unsafe.Pointer(&b[0]))&3 != 0 {
		return false
	}
	indexRows(&dst[0], &b[0], &columns[0], m, d)
	return true
}
