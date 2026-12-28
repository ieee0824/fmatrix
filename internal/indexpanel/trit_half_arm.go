//go:build arm.6 && !purego && (!armprobe || tritprobe)

package indexpanel

// Both readers take trusted streams from the encoder or the validating caller.
// The table has packed (0,2) and (1,3) columns per slot. Its start is 8-byte
// aligned, src is 2-byte aligned, dst is 4-byte aligned, and m is positive.
// The low end contains little-endian halfword byte offsets into the table.
// Reading backwards, the high end contains 128-t, where t is the row width.
//
//go:noescape
func tritHalfARM(dst *int32, src *byte, table *uint32, size, m int)

// tritRefARM also accepts 255-t followed (backwards) by a distance minus
// one. Such a row has at most 126 terms and refers to an earlier output
// in this call. Only the destination may change.
//
//go:noescape
func tritRefARM(dst *int32, src *byte, table *uint32, size, m int)
