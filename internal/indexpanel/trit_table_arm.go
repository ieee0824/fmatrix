//go:build arm.6 && !purego && (!armprobe || tritprobe)

package indexpanel

// tritTableARM expands the 128 rows of a word-aligned signed B. Table is
// 8-byte aligned. Mode 0 writes B, 1 writes B,-B, 2 writes B,-B,2B,-2B,
// and 3 writes B,2B per row. Words store lanes (0,2) and (1,3).
//
//go:noescape
func tritTableARM(table *uint32, b *int8, mode int)
