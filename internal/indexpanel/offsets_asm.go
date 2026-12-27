//go:build !purego && ((arm64 && !armprobe) || (arm && arm.6 && armprobe && offsetprobe))

package indexpanel

//go:noescape
func copyUpper(out, fromMask8 *uint32)

//go:noescape
func strideRows(dst *int32, codes, table *uint32, rows int, mode OffsetMode)

//go:noescape
func rankRows(dst *int32, codes *byte, table *uint32, rows int, padded bool)
