//go:build !purego && ((arm64 && !armprobe) || (arm && arm.6 && armprobe && tripleprobe))

package indexpanel

//go:noescape
func tripleSingles(out *uint32, b *int8)

//go:noescape
func tripleBlock(out, pairs *uint32, fromZ2 *int8, n int)

//go:noescape
func tripleEight(dst *int32, codes, table *uint32, rows int)

//go:noescape
func tripleSeven(dst *int32, codes, table *uint32, rows int)
