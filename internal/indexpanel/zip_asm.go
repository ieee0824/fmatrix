//go:build !purego && ((arm64 && !armprobe) || (arm && arm.6 && armprobe && rivalprobe))

package indexpanel

//go:noescape
func zipRows(dst *int32, codes, table *uint32, high *uint64, rows int, carry bool)
