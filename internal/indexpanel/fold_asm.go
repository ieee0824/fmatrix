//go:build !purego && ((arm64 && !armprobe) || (arm && arm.6 && armprobe && rivalprobe))

package indexpanel

//go:noescape
func subsetBlock(out *uint32, b *int8, width int)

//go:noescape
func subsetEnds(out, head, tail *uint32, width, k int)

//go:noescape
func foldRows(dst *int32, codes *uint16, table *uint32, desc *uint64, rows, q int)
