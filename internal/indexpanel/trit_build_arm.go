//go:build arm.6 && !purego && (!armprobe || tritprobe)

package indexpanel

// tritBuildARM applies count validated x +/- y -> z instructions in order.
// Only table is writable. The caller supplies 1..4096 instructions, a
// word-aligned program and a doubleword-aligned table with B in slots 0..127.
// Bits [8:0], [17:9], 19 and [31:23] encode x, y, subtract and z.
// All remaining bits are zero. Slots are physical indices, not byte offsets.
//
//go:noescape
func tritBuildARM(table *uint32, program *byte, count int)

// tritBuildDualARM uses the same ABI and preserves adjacent +/- pairs.
// Physical x and z are even. The low bit of physical y selects the
// negative member of its pair, and bit 19 of the instruction is zero.
//
//go:noescape
func tritBuildDualARM(table *uint32, program *byte, count int)
