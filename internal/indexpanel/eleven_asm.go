//go:build !purego && ((arm64 && !armprobe) || (arm && arm.6 && armprobe && elevenprobe))

package indexpanel

//go:noescape
func elevenRows(dst *int32, b *int8, codes, table *uint32, rows int, lo *uint16, hi *byte, upper *uint32)
