//go:build !purego && ((arm64 && !armprobe) || (arm && arm.6 && armprobe && unionprobe))

package indexpanel

//go:noescape
func unionRows(dst *int32, masks, table *uint32, rows, id int)
