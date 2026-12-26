//go:build !purego && ((arm64 && !armprobe) || (arm && arm.6 && armprobe && nestedprobe))

package indexpanel

//go:noescape
func nestedRows(dst *int32, b *int8, codes, table *uint32, rows, pairs int, lo *uint16, hi *byte)
