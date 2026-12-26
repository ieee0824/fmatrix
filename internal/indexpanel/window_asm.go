//go:build !purego && ((arm64 && !armprobe) || (arm && arm.6 && armprobe && windowprobe))

package indexpanel

//go:noescape
func winSums(out, pairs *uint32)

//go:noescape
func winRows(dst *int32, codes *uint16, table *uint32, rows, stride int)
