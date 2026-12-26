//go:build !purego && ((arm64 && !armprobe) || (arm && arm.6 && armprobe && splitprobe))

package indexpanel

//go:noescape
func splitStrip(out, pairs *uint32, other *int8, width, rows int)

//go:noescape
func sevenCompact(dst *int32, codes *byte, table *uint32, rows, single int)
