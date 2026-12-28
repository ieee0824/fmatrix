//go:build arm.6 && !purego && (!armprobe || tritprobe)

package indexpanel

// tritSplitARM reads m>0 rows of internally validated selectors. At the
// low end: positive then negative little-endian byte offsets into table.
// At the high end, reading backwards: 128-positive, 128-negative per row.
// Offsets are 8-byte aligned. Each slot is (lane0,lane2),(lane1,lane3).
// The caller guarantees the bounds, alignments and signed halfword range.
//
//go:noescape
func tritSplitARM(dst *int32, src *byte, table *uint32, size, m int)
