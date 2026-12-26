//go:build !purego && ((arm64 && !armprobe) || (arm && arm.6 && armprobe && quotaprobe))

package indexpanel

//go:noescape
func unrolled16(dst *int32, b *int8, cols *byte, rows int)

//go:noescape
func quotaFill(out *uint32, x, y *int8, rows, width, step int)

//go:noescape
func quotaRows(dst *int32, b *int8, codes, table *uint32, rows, pairs int)
