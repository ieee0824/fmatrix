//go:build !purego && ((arm64 && !armprobe) || (arm && arm.6 && armprobe && tenprobe))

package indexpanel

//go:noescape
func tenRows(dst *int32, b *int8, codes, table *uint32, rows int, lo, meta, left, right *uint16, upper *uint32)
